package room

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

const (
	pollInterval   = 10 * time.Second
	awayInterval   = 15 * time.Second
	boundaryRetry  = 2 * time.Second
	settleTime     = 3 * time.Second // until Spotify reports the effect of a command
	maxBackoff     = time.Minute
	giveUpAfter    = 10 * time.Minute
	maxAttempts    = 3
	maxLoaded      = 50
	initialLead    = 500 * time.Millisecond
	maxLead        = 2500 * time.Millisecond
	almostOver     = 2 * time.Second
	handoverMargin = 200 * time.Millisecond
	untilSomething = 24 * time.Hour // only a wake-up ends this wait earlier
)

// Player controls the Spotify app of one person.
type Player interface {
	Playback(ctx context.Context) (*spotify.Playback, error)
	Devices(ctx context.Context) ([]spotify.Device, error)
	Play(ctx context.Context, uris []string, position time.Duration, deviceID string) error
	Resume(ctx context.Context) error
	Next(ctx context.Context) error
	Pause(ctx context.Context) error
	Seek(ctx context.Context, position time.Duration) error
	PlayInOrder(ctx context.Context) error
}

// command is what Spotify was told last. The delay of play and seek is learned.
type command string

const (
	play   command = "play" // loads the list of songs
	resume command = "resume"
	next   command = "next"
	seekTo command = "seek"
	none   command = "none" // the app was right already
)

type Status string

const (
	StatusReady        Status = "ready" // the room is paused
	StatusSyncing      Status = "syncing"
	StatusInSync       Status = "in_sync"
	StatusNoDevice     Status = "no_device"
	StatusPaused       Status = "paused"
	StatusElsewhere    Status = "elsewhere"
	StatusUnreachable  Status = "unreachable"
	StatusLoginExpired Status = "login_expired"
	StatusNotAllowed   Status = "not_allowed"
	StatusNoPremium    Status = "no_premium"
)

type Person struct {
	ID       string
	Name     string
	ImageURL string
}

// listener makes one Spotify app follow the room. Each one runs on its own, so
// a closed app or a lost connection never affects the others.
type listener struct {
	person Person
	room   *Room
	player Player
	log    *slog.Logger
	stop   context.CancelFunc
	done   chan struct{}
	wake   chan struct{}

	// Guarded by the mutex of the room.
	status  Status
	drift   time.Duration
	device  string
	request *request

	// Only used by the goroutine of the listener.
	epoch       int    // the last change of the room that was followed
	loaded      []Item // the songs that Spotify plays without further commands
	index       int    // the current one of them
	deviceID    string
	last        command
	leads       map[command]time.Duration // how much earlier commands have to be sent
	ahead       time.Duration             // how far the app was ahead of the room when last seen
	following   bool                      // Spotify plays because of us
	confirmed   bool
	eager       bool // the person asked for music, so it may replace their own
	away        bool
	awaySince   time.Time
	lostSince   time.Time
	attempts    int
	corrections int
	failures    int
	nextCheck   time.Time
	retryAt     time.Time
}

// request is the wish of a person to listen again, if given on a certain device.
type request struct{ deviceID string }

func (l *listener) run(ctx context.Context) {
	defer close(l.done)
	for {
		timer := time.NewTimer(l.step(ctx))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-l.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// step does what is due now and returns the time until the next step.
func (l *listener) step(ctx context.Context) time.Duration {
	state, epoch, wish := l.room.observe(l)
	if wish != nil {
		l.away, l.eager, l.epoch = false, true, -1
		l.attempts, l.corrections, l.failures = 0, 0, 0
		l.lostSince, l.retryAt = time.Time{}, time.Time{}
		if wish.deviceID != "" {
			l.deviceID, l.loaded = wish.deviceID, nil
		}
	}

	now := time.Now()
	switch {
	case !state.Playing:
		return l.rest(ctx, epoch)
	case l.away:
		return l.watchForReturn(ctx, state)
	case now.Before(l.retryAt):
		return l.retryAt.Sub(now)
	case l.epoch != epoch:
		l.attempts = 0
		return l.follow(ctx, state, epoch)
	}

	if current := state.Queue[0]; !l.isLoaded(l.index, current) {
		if !l.isLoaded(l.index+1, current) {
			return l.start(ctx, state, epoch)
		}
		// Spotify has moved on by itself, without a gap.
		l.index++
		l.attempts = 0
		l.nextCheck = now.Add(settleTime)
	}
	handover := l.untilHandover(state, now)
	switch {
	case handover <= 0:
		return l.handOver(ctx, state, epoch)
	case now.Before(l.nextCheck):
		return min(handover, l.nextCheck.Sub(now))
	}
	return min(handover, l.check(ctx, state, epoch))
}

// untilHandover is the time until the app has to know that another song comes
// next than the one it has loaded.
func (l *listener) untilHandover(state State, now time.Time) time.Duration {
	if len(state.Queue) < 2 || l.isLoaded(l.index+1, state.Queue[1]) {
		return untilSomething
	}
	return state.Remaining(now) - l.ahead - l.leads[play] - handoverMargin
}

// handOver sends the next song just before the current one ends. Any later, and
// the app would begin the wrong one.
func (l *listener) handOver(ctx context.Context, state State, epoch int) time.Duration {
	now := time.Now()
	end := now.Add(state.Remaining(now))
	state.Advance(end)
	l.retryAt = end // the room itself is still in the current song
	return l.start(ctx, state, epoch)
}

// rest pauses the music that we have started.
func (l *listener) rest(ctx context.Context, epoch int) time.Duration {
	if l.following {
		if err := l.player.Pause(ctx); err != nil && !errors.Is(err, spotify.ErrNoDevice) {
			return l.fail(err)
		}
		l.following = false
	}
	l.epoch = -1
	if !l.away {
		l.show(StatusReady, 0)
	}
	return untilSomething
}

// follow makes Spotify do what has changed in the room. It avoids sending the
// list again, because an app that loads a song starts it from the beginning.
func (l *listener) follow(ctx context.Context, state State, epoch int) time.Duration {
	now, current := time.Now(), state.Queue[0]
	if left := state.Remaining(now); left < almostOver {
		return max(left, 0) + 50*time.Millisecond
	}
	if !l.following || l.eager {
		return l.takeOver(ctx, state, epoch)
	}

	var err error
	switch {
	case l.isLoaded(l.index, current):
		err = l.seek(ctx, state)
	case l.isLoaded(l.index+1, current) && state.clock(now) < startTolerance:
		if err = l.player.Next(ctx); err == nil {
			l.index++
			l.sent(next, 0)
		}
	default:
		return l.start(ctx, state, epoch)
	}
	return l.settle(ctx, state, epoch, err)
}

// takeOver looks first, because the person may have used their app meanwhile.
func (l *listener) takeOver(ctx context.Context, state State, epoch int) time.Duration {
	seen, err := l.player.Playback(ctx)
	if err != nil {
		return l.fail(err)
	}
	if !l.eager && seen != nil && seen.Playing && !playsAny(seen, state.Queue) {
		// Pressing play must not replace what someone else is listening to.
		return l.stepAway(StatusElsewhere)
	}
	if seen == nil || !l.isLoaded(l.index, state.Queue[0]) || !plays(seen, state.Queue[0]) {
		return l.start(ctx, state, epoch)
	}

	l.last = none
	if drift := seen.Position - state.PositionAt(seen.At); drift.Abs() > startTolerance {
		err = l.seek(ctx, state)
	}
	if err == nil && !seen.Playing {
		if err = l.player.Resume(ctx); err == nil {
			l.sent(resume, seen.Position)
		}
	}
	return l.settle(ctx, state, epoch, err)
}

// settle waits for the effect of a command. If Spotify refuses the command, the
// list of songs is the way that always works.
func (l *listener) settle(ctx context.Context, state State, epoch int, err error) time.Duration {
	var refused *spotify.APIError
	switch {
	case errors.Is(err, spotify.ErrNoDevice), errors.As(err, &refused) && refused.Status < 500:
		return l.start(ctx, state, epoch)
	case err != nil:
		return l.fail(err)
	}
	l.epoch = epoch
	l.following, l.confirmed, l.eager = true, false, false
	l.corrections, l.failures, l.lostSince = 0, 0, time.Time{}
	l.nextCheck = time.Now().Add(settleTime)
	l.show(StatusSyncing, 0)
	return settleTime
}

func (l *listener) seek(ctx context.Context, state State) error {
	position := l.target(state, seekTo)
	err := l.player.Seek(ctx, position)
	if err == nil {
		l.sent(seekTo, position)
	}
	return err
}

// target is ahead of the clock by the time that Spotify needs to react.
func (l *listener) target(state State, name command) time.Duration {
	return max(0, state.clock(time.Now())+l.leads[name])
}

func (l *listener) sent(name command, position time.Duration) {
	l.last = name
	l.log.Info("sent to Spotify", "command", name, "position", position.Round(time.Millisecond))
}

// start sends the current song and the ones after it.
func (l *listener) start(ctx context.Context, state State, epoch int) time.Duration {
	if left := state.Remaining(time.Now()); left < almostOver {
		return max(left, 0) + 50*time.Millisecond
	}

	items := state.Queue[:min(len(state.Queue), maxLoaded)]
	if err := l.sendPlay(ctx, state, items); err != nil {
		if errors.Is(err, spotify.ErrNoDevice) {
			return l.lost()
		}
		return l.fail(err)
	}
	l.loaded, l.index = items, 0
	return l.settle(ctx, state, epoch, nil)
}

// sendPlay prefers the device the person has used before. It never picks one
// of several on its own, because that could be the speaker in another room.
func (l *listener) sendPlay(ctx context.Context, state State, items []Item) error {
	uris := make([]string, len(items))
	for i, item := range items {
		uris[i] = item.Track.URI
	}
	send := func(deviceID string) error {
		position := l.target(state, play)
		err := l.player.Play(ctx, uris, position, deviceID)
		if err == nil {
			l.sent(play, position)
		}
		return err
	}

	err := send(l.deviceID)
	if errors.Is(err, spotify.ErrNoDevice) && l.deviceID != "" {
		err = send("")
	}
	if !errors.Is(err, spotify.ErrNoDevice) || !l.eager {
		return err
	}
	devices, listErr := l.player.Devices(ctx)
	if listErr != nil {
		return listErr
	}
	if len(devices) != 1 {
		return err
	}
	return send(devices[0].ID)
}

// check compares the Spotify app with the room and corrects it if necessary.
func (l *listener) check(ctx context.Context, state State, epoch int) time.Duration {
	seen, err := l.player.Playback(ctx)
	if err != nil {
		return l.fail(err)
	}
	l.failures = 0
	l.nextCheck = time.Now().Add(pollInterval)

	want := expectation{
		item: state.Queue[0], loaded: l.loaded, index: l.index,
		confirmed: l.confirmed, tolerance: tolerance,
	}
	first := !l.confirmed
	if first && l.corrections == 0 {
		want.tolerance = startTolerance
	}
	if seen != nil {
		want.position, want.remaining = state.PositionAt(seen.At), state.Remaining(seen.At)
		l.deviceID = seen.Device.ID
		l.room.setDevice(l, seen.Device.Name)
		if seen.Shuffle || seen.Repeat {
			if err := l.player.PlayInOrder(ctx); err != nil {
				return l.fail(err)
			}
		}
	}

	result, drift := judge(want, seen)
	switch result {
	case inSync, seek:
		if first {
			l.log.Info("seen in Spotify", "after", l.last, "drift", drift.Round(time.Millisecond), "device", seen.Device.Type)
			if lead, learned := l.leads[l.last]; learned {
				l.leads[l.last] = min(max(0, lead-drift/2), maxLead)
			}
		}
		l.confirmed, l.attempts, l.ahead = true, 0, drift
		if result == inSync {
			l.corrections = 0
			l.show(StatusInSync, drift)
			break
		}
		if err := l.seek(ctx, state); err != nil {
			return l.fail(err)
		}
		// Correcting again and again would be worse than the difference itself.
		l.confirmed = false
		l.corrections++
		l.nextCheck = time.Now().Add(backoff(settleTime, l.corrections-1))
		l.show(StatusSyncing, drift)
	case wait:
		l.nextCheck = time.Now().Add(boundaryRetry)
	case restart:
		if l.attempts++; l.attempts > maxAttempts {
			return l.stepAway(StatusPaused)
		}
		return l.start(ctx, state, epoch)
	case pausedByUser:
		return l.stepAway(StatusPaused)
	case playsOther:
		return l.stepAway(StatusElsewhere)
	case deviceVanished:
		return l.lost()
	}
	return time.Until(l.nextCheck)
}

// stepAway leaves the Spotify app alone until the person returns.
func (l *listener) stepAway(status Status) time.Duration {
	l.away, l.awaySince, l.following, l.epoch = true, time.Now(), false, -1
	if status == StatusElsewhere {
		l.loaded = nil // replaced by their own music
	}
	l.show(status, 0)
	return awayInterval
}

// watchForReturn notices when someone continues with a song of the room.
func (l *listener) watchForReturn(ctx context.Context, state State) time.Duration {
	status := l.room.statusOf(l)
	if (status != StatusPaused && status != StatusElsewhere) || time.Since(l.awaySince) > giveUpAfter {
		return untilSomething
	}
	if now := time.Now(); now.Before(l.nextCheck) {
		return l.nextCheck.Sub(now)
	}
	l.nextCheck = time.Now().Add(awayInterval)
	seen, err := l.player.Playback(ctx)
	if err != nil {
		return l.fail(err)
	}
	if seen == nil || !seen.Playing || (!playsAny(seen, state.Queue) && !playsAny(seen, l.loaded)) {
		return awayInterval
	}
	l.away, l.following, l.deviceID = false, true, seen.Device.ID
	return 0
}

// lost waits for a Spotify app to appear.
func (l *listener) lost() time.Duration {
	now := time.Now()
	if l.lostSince.IsZero() {
		l.lostSince = now
	}
	l.following, l.epoch, l.loaded = false, -1, nil
	l.show(StatusNoDevice, 0)
	if now.Sub(l.lostSince) > giveUpAfter {
		l.away = true
		return untilSomething
	}
	l.retryAt = now.Add(pollInterval)
	return pollInterval
}

func (l *listener) fail(err error) time.Duration {
	if errors.Is(err, context.Canceled) {
		return untilSomething
	}
	for cause, status := range map[error]Status{
		spotify.ErrLoginExpired:    StatusLoginExpired,
		spotify.ErrNotAllowed:      StatusNotAllowed,
		spotify.ErrPremiumRequired: StatusNoPremium,
	} {
		if errors.Is(err, cause) {
			l.log.Warn("listener cannot follow", "reason", err)
			return l.stepAway(status)
		}
	}

	delay := backoff(settleTime, l.failures)
	var limit *spotify.RateLimitError
	if errors.As(err, &limit) {
		delay = max(time.Until(limit.Until), time.Second)
	}
	l.failures++
	l.log.Warn("Spotify request failed", "error", err, "retry_in", delay.Round(time.Millisecond))
	if l.failures >= maxAttempts {
		l.show(StatusUnreachable, 0)
	}
	l.nextCheck = time.Now().Add(delay)
	l.retryAt = l.nextCheck
	return delay
}

func (l *listener) show(status Status, drift time.Duration) {
	l.room.setStatus(l, status, drift.Round(100*time.Millisecond))
}

func (l *listener) poke() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *listener) isLoaded(index int, item Item) bool {
	return index < len(l.loaded) && l.loaded[index].ID == item.ID
}

func playsAny(seen *spotify.Playback, items []Item) bool {
	for _, item := range items {
		if plays(seen, item) {
			return true
		}
	}
	return false
}

func backoff(base time.Duration, step int) time.Duration {
	return min(base<<min(step, 10), maxBackoff)
}
