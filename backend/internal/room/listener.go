package room

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// Spotify allows an app only a limited number of requests per day. One listener
// needs about 400 per hour with these intervals.
const (
	pollInterval   = 20 * time.Second
	queueInterval  = 20 * time.Second
	awayInterval   = 15 * time.Second
	boundaryRetry  = 2 * time.Second
	deviceRetry    = 10 * time.Second
	settleTime     = 3 * time.Second // until Spotify reports the effect of a command
	maxBackoff     = time.Minute
	giveUpAfter    = 10 * time.Minute // without a Spotify app
	awayLimit      = 3 * time.Hour
	wishLasts      = time.Minute
	maxAttempts    = 3
	maxLoaded      = 50
	initialLead    = 500 * time.Millisecond
	maxLead        = 2500 * time.Millisecond
	almostOver     = 2 * time.Second
	lastQueueLook  = 8 * time.Second // before the end of a song
	lastLook       = 7 * time.Second // before sending the next song
	lookLasts      = 5 * time.Second
	handoverMargin = 200 * time.Millisecond
	untilSomething = 24 * time.Hour // only a wake-up ends this wait earlier
)

// Player controls the Spotify app of one person.
type Player interface {
	Playback(ctx context.Context) (*spotify.Playback, error)
	Queue(ctx context.Context) (*spotify.Queue, error)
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
	pause  command = "pause"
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
	StatusUnplayable   Status = "unplayable" // the app does not play this song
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
	epoch       int // the last change of the room that was followed
	upcoming    upcoming
	deviceID    string
	last        command
	leads       map[command]time.Duration // how much earlier commands have to be sent
	ahead       time.Duration             // how far the app was ahead of the room when last seen
	ends        time.Time                 // the song in the app, if it is not ahead
	following   bool                      // Spotify plays because of us
	confirmed   bool
	eager       bool // the person asked for music and has not got it yet
	wishedAt    time.Time
	unsure      bool // whether the person still listens, so a paused app stays paused
	away        bool
	awaySince   time.Time
	lostSince   time.Time
	attempts    int
	skipped     string // ID of the item that the app does not play
	corrections int
	failures    int
	seenAt      time.Time
	nextCheck   time.Time
	nextLook    time.Time // at the queue of the app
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
		l.away, l.eager, l.unsure, l.epoch = false, true, false, -1
		l.wishedAt, l.skipped = time.Now(), ""
		l.attempts, l.corrections, l.failures = 0, 0, 0
		l.lostSince, l.retryAt = time.Time{}, time.Time{}
		if wish.deviceID != "" {
			l.deviceID = wish.deviceID
			l.upcoming.forget()
		}
	}

	if l.skipped != "" && state.Playing && l.skipped != state.Queue[0].ID {
		status, left := l.hasLeft(ctx)
		l.skipped, l.epoch = "", -1
		l.upcoming.forget()
		if left {
			return l.stepAway(status)
		}
	}
	now := time.Now()
	switch {
	case !state.Playing:
		return l.rest(ctx)
	case l.skipped != "":
		return untilSomething
	case l.away:
		return l.watchForReturn(ctx, state)
	case now.Before(l.retryAt):
		return l.retryAt.Sub(now)
	case l.epoch != epoch:
		l.attempts = 0
		return l.follow(ctx, state, epoch)
	}
	l.ends = now.Add(state.Remaining(now))

	if current := state.Queue[0]; !l.upcoming.isCurrent(current) {
		if !l.upcoming.isNext(current) {
			return l.start(ctx, state, epoch)
		}
		// Spotify has moved on by itself, without a gap.
		l.advance(ctx, current)
		l.attempts = 0
		l.nextCheck = now.Add(settleTime)
	}

	handover := l.untilHandover(state, now)
	if last := now.Add(handover - lastLook); l.confirmed && l.seenAt.Before(last) && last.Before(l.nextCheck) {
		l.nextCheck = last // someone who has just paused should not hear the next song
	}
	switch {
	case handover <= 0:
		return l.handOver(ctx, state, epoch)
	case !now.Before(l.nextCheck):
		return min(handover, l.check(ctx, state, epoch), time.Until(l.nextLook))
	case !now.Before(l.nextLook):
		l.lookAtQueue(ctx, state)
		return 0
	}
	return min(handover, l.nextCheck.Sub(now), l.nextLook.Sub(now))
}

func (l *listener) advance(ctx context.Context, current Item) {
	if l.upcoming.advance(current) {
		l.room.saveQueued(ctx, l)
	}
}

// untilHandover is the time until the app has to know that something else comes
// next than it expects.
func (l *listener) untilHandover(state State, now time.Time) time.Duration {
	left := state.Remaining(now) - l.ahead - handoverMargin
	switch {
	case !l.following:
		return untilSomething
	case len(state.Queue) == 1:
		return left // without a pause, the app would start the song again
	case l.upcoming.isNext(state.Queue[1]):
		return untilSomething
	}
	return left - l.leads[play]
}

// handOver sends the next song just before the current one ends. Any later, and
// the app would begin the wrong one.
func (l *listener) handOver(ctx context.Context, state State, epoch int) time.Duration {
	now := time.Now()
	end := now.Add(state.Remaining(now))
	l.retryAt = end // the room itself is still in the current song
	if len(state.Queue) == 1 {
		if err := l.player.Pause(ctx); err == nil {
			l.sent(pause, 0)
			l.following = false
		}
		return time.Until(end)
	}
	state.Advance(end)
	return l.start(ctx, state, epoch)
}

// rest pauses the music that we have started.
func (l *listener) rest(ctx context.Context) time.Duration {
	if status, left := l.hasLeft(ctx); left {
		l.stepAway(status)
	} else if l.following {
		if err := l.player.Pause(ctx); err != nil && !errors.Is(err, spotify.ErrNoDevice) {
			return l.fail(err)
		}
		l.following = false
	}
	l.unsure, l.skipped, l.epoch = false, "", -1
	l.lostSince = time.Time{}
	if l.room.statusOf(l) == StatusNoDevice {
		l.away = false // the app only has to be open when the music starts
	}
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
	if status, left := l.hasLeft(ctx); left {
		return l.stepAway(status)
	}

	var err error
	switch {
	case l.upcoming.isCurrent(current):
		err = l.seek(ctx, state)
	case l.upcoming.isNext(current) && state.clock(now) < startTolerance && l.ends.Sub(now)-l.ahead > almostOver:
		// Any later, and the app might be in the next song already.
		if err = l.player.Next(ctx); err == nil {
			l.advance(ctx, current)
			l.sent(next, 0)
		}
	default:
		return l.start(ctx, state, epoch)
	}
	return l.settle(ctx, state, epoch, err)
}

// hasLeft looks before a command whether the person has paused their app or
// chosen other music meanwhile. The command would overrule them.
func (l *listener) hasLeft(ctx context.Context) (Status, bool) {
	left := time.Until(l.ends)
	played := l.upcoming.current.Track.Duration - left
	switch {
	case !l.following:
		return "", false
	case l.skipped != "": // nobody has looked for minutes
	case !l.confirmed, time.Since(l.seenAt) < lookLasts, min(left, played) < boundary:
		return "", false
	}
	seen, err := l.player.Playback(ctx)
	if err != nil || seen == nil {
		return "", false // the command fails as well
	}
	l.seenAt = time.Now()
	switch {
	case !seen.Playing:
		return StatusPaused, true
	case !l.upcoming.knows(seen):
		return StatusElsewhere, true
	}
	return "", false
}

// takeOver looks first, because the person may have used their app meanwhile.
func (l *listener) takeOver(ctx context.Context, state State, epoch int) time.Duration {
	seen, err := l.player.Playback(ctx)
	if err != nil {
		return l.fail(err)
	}
	unsure := l.unsure
	l.unsure = false
	switch playing := seen != nil && seen.Playing; {
	case l.eager && time.Since(l.wishedAt) < wishLasts:
	case playing && unsure && !playsAny(seen, state.Queue) && state.clock(seen.At) < boundary:
		l.unsure = true // probably still in the song that has just ended
		return boundaryRetry
	case playing && !playsAny(seen, state.Queue):
		// Pressing play must not replace what someone else is listening to.
		return l.stepAway(StatusElsewhere)
	case !playing && unsure:
		return l.stepAway(StatusPaused)
	}
	if seen == nil || !l.upcoming.isCurrent(state.Queue[0]) || !plays(seen, state.Queue[0]) {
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
	l.epoch, l.ends = epoch, time.Now().Add(state.Remaining(time.Now()))
	l.following, l.confirmed, l.eager = true, false, false
	l.corrections, l.failures, l.lostSince = 0, 0, time.Time{}
	l.nextCheck = time.Now().Add(settleTime)
	l.nextLook = l.nextCheck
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

	songs := listFor(state.Queue)
	if err := l.sendPlay(ctx, state, songs); err != nil {
		if errors.Is(err, spotify.ErrNoDevice) {
			return l.lost()
		}
		return l.fail(err)
	}
	l.upcoming.load(songs)
	return l.settle(ctx, state, epoch, nil)
}

// sendPlay prefers the device the person has used before. It never picks one
// of several on its own, because that could be the speaker in another room.
func (l *listener) sendPlay(ctx context.Context, state State, songs []Item) error {
	uris := make([]string, len(songs))
	for i, item := range songs {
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

// lookAtQueue takes over the songs that the person has queued in their Spotify
// app. The room plays them when it is their turn.
func (l *listener) lookAtQueue(ctx context.Context, state State) {
	now := time.Now()
	l.nextLook = now.Add(queueInterval)
	if left := state.Remaining(now) - lastQueueLook; left > settleTime {
		l.nextLook = now.Add(min(queueInterval, left))
	}
	queue, err := l.player.Queue(ctx)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			l.log.Warn("could not read the queue in Spotify", "error", err)
			l.nextLook = now.Add(maxBackoff)
		}
		return
	}
	if !plays(&spotify.Playback{Track: queue.Current}, l.upcoming.current) {
		// The app is a moment ahead or behind, so our own songs could look like
		// queued by the person.
		if state.clock(now) < boundary {
			l.nextLook = now.Add(settleTime)
		}
		return
	}
	queued, ok := l.upcoming.queuedIn(queue.Next)
	if !ok {
		l.log.Info("the queue in Spotify does not contain the loaded songs", "songs", len(queue.Next))
		return
	}
	missing, err := l.takeOverSongs(ctx, l.upcoming.newIn(queued))
	if err != nil {
		l.log.Error("could not take over songs from Spotify", "error", err)
		return // the next look finds them again
	}
	if l.upcoming.setQueued(queued, missing) {
		l.room.saveQueued(ctx, l)
	}
}

// comesNext asks the app whether a song is still to come. If not, the app does not
// play it, and Spotify has picked another one.
func (l *listener) comesNext(ctx context.Context, item Item) bool {
	queue, err := l.player.Queue(ctx)
	return err == nil && slices.ContainsFunc(queue.Next, func(track spotify.Track) bool {
		return plays(&spotify.Playback{Track: track}, item)
	})
}

// takeOverSongs returns the songs that do not fit yet.
func (l *listener) takeOverSongs(ctx context.Context, tracks []spotify.Track) (missing []spotify.Track, err error) {
	if len(tracks) == 0 {
		return nil, nil
	}
	added, err := l.room.addFromSpotify(ctx, l.person.ID, tracks)
	if err != nil && !errors.Is(err, ErrQueueFull) {
		return tracks, err
	}
	if added > 0 {
		l.log.Info("took over songs from Spotify", "found", len(tracks), "added", added)
	}
	return tracks[added:], nil
}

// check compares the Spotify app with the room and corrects it if necessary.
func (l *listener) check(ctx context.Context, state State, epoch int) time.Duration {
	seen, err := l.player.Playback(ctx)
	if err != nil {
		return l.fail(err)
	}
	l.failures, l.seenAt = 0, time.Now()
	l.nextCheck = l.seenAt.Add(pollInterval)

	want := expectation{item: state.Queue[0], known: l.upcoming.knows, confirmed: l.confirmed, tolerance: tolerance}
	first := !l.confirmed
	if first && l.corrections == 0 {
		want.tolerance = startTolerance
	}
	if seen != nil {
		want.position, want.remaining = state.PositionAt(seen.At), state.Remaining(seen.At)
		l.deviceID = seen.Device.ID
		l.room.setDevice(l, seen.Device.Name)
	}

	result, drift := judge(want, seen)
	if playsOurs := result == inSync || result == seek || result == restart; playsOurs && (seen.Shuffle || seen.Repeat) {
		// Not vital: if the next song is a wrong one, the next check notices it.
		if err := l.player.PlayInOrder(ctx); err != nil {
			l.log.Warn("could not turn off shuffle and repeat", "error", err)
		}
	}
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
	case queuedByUser, restart:
		if result == queuedByUser && seen.Track.ID != "" && l.attempts == 0 && l.comesNext(ctx, state.Queue[0]) {
			if _, err := l.takeOverSongs(ctx, []spotify.Track{seen.Track}); err != nil {
				l.log.Error("could not take over a song from Spotify", "error", err)
			}
		}
		if l.attempts++; l.attempts <= maxAttempts {
			return l.start(ctx, state, epoch)
		}
		if !seen.Playing {
			return l.stepAway(StatusPaused)
		}
		return l.skip(ctx, state.Queue[0], seen)
	case pausedByUser:
		return l.stepAway(StatusPaused)
	case playsOther:
		return l.stepAway(StatusElsewhere)
	case deviceVanished:
		return l.lost()
	}
	return time.Until(l.nextCheck)
}

// skip waits for the next song, because the app plays another one each time. Some
// songs are not available in every country. If the other one is from the room, it
// goes on meanwhile: a phone would close an app that is silent for minutes.
func (l *listener) skip(ctx context.Context, item Item, seen *spotify.Playback) time.Duration {
	if !l.upcoming.knows(seen) {
		if err := l.player.Pause(ctx); err != nil {
			return l.fail(err)
		}
		l.following = false
	}
	l.skipped = item.ID
	l.show(StatusUnplayable, 0)
	return untilSomething
}

// stepAway leaves the Spotify app alone until the person returns.
func (l *listener) stepAway(status Status) time.Duration {
	l.away, l.awaySince, l.following, l.eager, l.epoch = true, time.Now(), false, false, -1
	if status == StatusElsewhere {
		l.upcoming.forget() // replaced by their own music
	}
	l.show(status, 0)
	return awayInterval
}

// watchForReturn notices when someone continues with a song of the room. The
// longer they are away, the less often it looks.
func (l *listener) watchForReturn(ctx context.Context, state State) time.Duration {
	status := l.room.statusOf(l)
	since := time.Since(l.awaySince)
	if (status != StatusPaused && status != StatusElsewhere) || since > awayLimit {
		return untilSomething
	}
	if now := time.Now(); now.Before(l.nextCheck) {
		return l.nextCheck.Sub(now)
	}
	interval := awayInterval + since/20
	l.nextCheck = time.Now().Add(interval)
	seen, err := l.player.Playback(ctx)
	if err != nil {
		return l.fail(err)
	}
	l.failures = 0
	if seen == nil || !seen.Playing || (!playsAny(seen, state.Queue) && !playsAny(seen, l.upcoming.loaded)) {
		return interval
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
	l.upcoming.forget()
	l.show(StatusNoDevice, 0)
	if now.Sub(l.lostSince) > giveUpAfter {
		l.away = true
		return untilSomething
	}
	l.retryAt = now.Add(deviceRetry)
	return deviceRetry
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
	if l.failures >= maxAttempts && !l.away {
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
	return slices.ContainsFunc(items, func(item Item) bool { return plays(seen, item) })
}

func backoff(base time.Duration, step int) time.Duration {
	return min(base<<min(step, 10), maxBackoff)
}
