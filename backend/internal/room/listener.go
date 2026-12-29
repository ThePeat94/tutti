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
	untilSomething = 24 * time.Hour // only a wake-up ends this wait earlier
)

// Player controls the Spotify app of one person.
type Player interface {
	Playback(ctx context.Context) (*spotify.Playback, error)
	Devices(ctx context.Context) ([]spotify.Device, error)
	Play(ctx context.Context, uris []string, position time.Duration, deviceID string) error
	Pause(ctx context.Context) error
	Seek(ctx context.Context, position time.Duration) error
	PlayInOrder(ctx context.Context) error
}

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
	epoch       int    // the last command of the room that was carried out
	loaded      []Item // the songs that Spotify plays without further commands
	index       int    // the current one of them
	deviceID    string
	lead        time.Duration // how much earlier commands have to be sent
	following   bool          // Spotify plays because of us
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
			l.deviceID = wish.deviceID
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
		return l.start(ctx, state, epoch)
	}

	if current := state.Queue[0]; l.loaded[l.index].ID != current.ID {
		if l.index+1 == len(l.loaded) || l.loaded[l.index+1].ID != current.ID {
			return l.start(ctx, state, epoch)
		}
		// Spotify has moved on by itself, without a gap.
		l.index++
		l.attempts = 0
		l.nextCheck = now.Add(settleTime)
	}
	if now.Before(l.nextCheck) {
		return l.nextCheck.Sub(now)
	}
	return l.check(ctx, state, epoch)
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

// start sends the current song and the ones after it.
func (l *listener) start(ctx context.Context, state State, epoch int) time.Duration {
	if left := state.Remaining(time.Now()); left < almostOver {
		return max(left, 0) + 50*time.Millisecond
	}
	if !l.eager && !l.following {
		// Pressing play must not replace what someone else is listening to.
		seen, err := l.player.Playback(ctx)
		if err != nil {
			return l.fail(err)
		}
		if seen != nil && seen.Playing && !playsAny(seen, state.Queue) {
			return l.stepAway(StatusElsewhere)
		}
	}

	items := state.Queue[:min(len(state.Queue), maxLoaded)]
	if err := l.sendPlay(ctx, state, items); err != nil {
		if errors.Is(err, spotify.ErrNoDevice) {
			return l.lost()
		}
		return l.fail(err)
	}
	l.epoch, l.loaded, l.index = epoch, items, 0
	l.following, l.confirmed, l.eager = true, false, false
	l.corrections, l.failures, l.lostSince = 0, 0, time.Time{}
	l.nextCheck = time.Now().Add(settleTime)
	l.show(StatusSyncing, 0)
	return settleTime
}

// sendPlay prefers the device the person has used before. It never picks one
// of several on its own, because that could be the speaker in another room.
func (l *listener) sendPlay(ctx context.Context, state State, items []Item) error {
	uris := make([]string, len(items))
	for i, item := range items {
		uris[i] = item.Track.URI
	}
	play := func(deviceID string) error {
		return l.player.Play(ctx, uris, max(0, state.clock(time.Now())+l.lead), deviceID)
	}

	err := play(l.deviceID)
	if errors.Is(err, spotify.ErrNoDevice) && l.deviceID != "" {
		err = play("")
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
	return play(devices[0].ID)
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
			l.lead = min(max(0, l.lead-drift/2), maxLead)
		}
		l.confirmed, l.attempts = true, 0
		if result == inSync {
			l.corrections = 0
			l.show(StatusInSync, drift)
			break
		}
		if err := l.player.Seek(ctx, max(0, state.clock(time.Now())+l.lead)); err != nil {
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
	if seen == nil || !seen.Playing || (!plays(seen, state.Queue[0]) && !playsAny(seen, l.loaded)) {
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
	l.following, l.epoch = false, -1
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
