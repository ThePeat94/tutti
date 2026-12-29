package room

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// Spotify allows an app only a limited number of requests, but whoever skips a
// song there wants the room to follow at once. So a room asks once per second as
// long as it plays, and everyone gets their share of that.
const (
	minInterval   = 2 * time.Second // between two questions to the same app
	perPerson     = time.Second
	minRest       = 3 * time.Second // while an app does not follow the room
	maxRest       = time.Minute
	boundaryRetry = 2 * time.Second
	deviceRetry   = 10 * time.Second
	settleTime    = 3 * time.Second // until Spotify reports the effect of a command
	maxBackoff    = time.Minute
	giveUpAfter   = 10 * time.Minute // without a Spotify app
	restLimit     = 3 * time.Hour
	wishLasts     = time.Minute
	maxAttempts   = 3
	maxLoaded     = 50
	initialLead   = 500 * time.Millisecond
	maxLead       = 2500 * time.Millisecond
	almostOver    = 2 * time.Second
	lastQueueLook = 8 * time.Second // before the end of a song
	lastLook      = 7 * time.Second // before sending the next song
	lookLasts     = 5 * time.Second
	freshLook     = time.Second // at the queue, before a skip
	maxPauses     = 3
	maxDoubts     = 3
	// More songs than this do not get into a queue between two looks.
	maxQueuedAtOnce = 3
	handoverMargin  = 200 * time.Millisecond
	untilSomething  = 24 * time.Hour // only a wake-up ends this wait earlier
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
	StopRepeating(ctx context.Context) error
	ContextTracks(ctx context.Context, uri string, after spotify.Track, shuffled bool, limit int) ([]spotify.Track, error)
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
	StatusAsleep       Status = "asleep"     // nothing has happened for hours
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

// listener makes one Spotify app follow the room, and the room follow the person
// who uses that app. Each one runs on its own, so a closed app or a lost
// connection never affects the others.
type listener struct {
	person Person
	room   *Room
	player Player
	log    *slog.Logger
	stop   context.CancelFunc
	done   chan struct{}
	wake   chan struct{}
	looks  chan chan struct{} // wishes to look at the queue now

	// Guarded by the mutex of the room.
	status  Status
	drift   time.Duration
	device  string
	request *request

	// Only used by the goroutine of the listener.
	epoch       int // the last change of the room that was followed
	upcoming    upcoming
	before      upcoming // the same, before the app went on to the current song
	previous    Item     // the song before the current one
	heard       string   // ID of the last item that was seen in the app
	heardAt     time.Time
	context     string // the playlist in the app
	shuffled    bool
	rest        *playlistRest // still to load
	deviceID    string
	last        command
	leads       map[command]time.Duration // how much earlier commands have to be sent
	ahead       time.Duration             // how far the app was ahead of the room when last seen
	ends        time.Time                 // the song in the app, if it is not ahead
	following   bool                      // Spotify plays because of us
	confirmed   bool
	eager       bool // the person asked for music and has not got it yet
	wishedAt    time.Time
	away        bool
	leftAt      time.Duration // the position in the app when the person left
	quiet       bool          // the app was silent when last seen, while it did not follow
	pauses      int           // sent in a row
	restSince   time.Time     // the app does not follow the room
	doubts      int
	lagging     bool
	lostSince   time.Time
	attempts    int
	skipped     string // ID of the item that the app does not play
	corrections int
	failures    int
	seenAt      time.Time
	nextCheck   time.Time
	lookedAt    time.Time // at the queue of the app
	nextLook    time.Time
	retryAt     time.Time
	saved       memory // as it is in the database
	saveAgain   time.Time
}

// request is the wish of a person to listen again, if given on a certain device.
type request struct{ deviceID string }

func (l *listener) run(ctx context.Context) {
	defer close(l.done)
	for {
		next := time.Now().Add(l.step(ctx))
		l.remember()
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-l.wake:
			timer.Stop()
		case looked := <-l.looks:
			timer.Stop()
			l.lookBeforeSkip(ctx)
			close(looked)
		case <-timer.C:
		}
	}
}

// step does what is due now and returns the time until the next step.
func (l *listener) step(ctx context.Context) time.Duration {
	state, epoch, wish := l.room.observe(l)
	if wish != nil {
		l.away, l.eager, l.epoch = false, true, -1
		l.wishedAt, l.skipped = time.Now(), ""
		l.attempts, l.corrections, l.failures = 0, 0, 0
		l.lostSince, l.retryAt, l.restSince, l.nextCheck = time.Time{}, time.Time{}, time.Time{}, time.Time{}
		if wish.deviceID != "" {
			l.deviceID = wish.deviceID
			l.upcoming.forget()
		}
	}

	if l.skipped != "" && state.Playing && l.skipped != state.Queue[0].ID {
		l.skipped, l.epoch = "", -1
	}
	now := time.Now()
	switch {
	case !state.Playing:
		return l.silence(ctx, state, epoch)
	case l.skipped != "", l.away:
		return l.watch(ctx, state, epoch)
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
		l.advance(current)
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
	case l.rest != nil:
		l.loadRest(ctx, state)
		return 0
	}
	return min(handover, l.nextCheck.Sub(now), l.nextLook.Sub(now))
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

// silence pauses the music that we have started.
func (l *listener) silence(ctx context.Context, state State, epoch int) time.Duration {
	if l.following {
		status, left := l.hasLeft(ctx)
		switch {
		case left && status == StatusPaused:
			l.stepAway(status)
		case left: // with something that they have just chosen
			l.quiet, l.nextCheck = true, time.Time{}
		default:
			if err := l.player.Pause(ctx); err != nil && !errors.Is(err, spotify.ErrNoDevice) {
				return l.fail(err)
			}
			l.quiet, l.pauses, l.nextCheck = false, 1, time.Now().Add(settleTime)
		}
		l.following = false
	}
	l.skipped, l.epoch = "", -1
	l.lostSince = time.Time{}
	if l.room.statusOf(l) == StatusNoDevice {
		l.away = false // the app only has to be open when the music starts
	}
	if !l.away {
		l.show(StatusReady, 0)
	}
	return l.watch(ctx, state, epoch)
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
	if l.confirmed {
		// The person may have done something meanwhile. The command would overrule
		// them, or skip one song too many if they have pressed the same button.
		if seen, err := l.player.Playback(ctx); err == nil && seen != nil {
			l.seenAt = time.Now()
			switch atBoundary := l.atBoundary(); {
			case plays(seen, current) && seen.Playing:
				return l.alreadyThere(ctx, state, epoch, seen)
			case atBoundary:
			case !seen.Playing:
				return l.leave(ctx, state, epoch, StatusPaused, seen)
			case seen.Track.ID == "":
				return l.leave(ctx, state, epoch, StatusElsewhere, seen)
			case !l.upcoming.knows(seen):
				return l.lead(ctx, state, epoch, seen, false)
			}
		}
	}

	var err error
	switch {
	case l.upcoming.isCurrent(current):
		err = l.seek(ctx, state)
	case l.upcoming.isNext(current) && l.ends.Sub(now)-l.ahead > almostOver:
		// Any later, and the app might be in the next song already.
		if err = l.player.Next(ctx); err == nil {
			l.advance(current)
			l.sent(next, 0)
			if state.clock(time.Now()) > startTolerance {
				err = l.seek(ctx, state)
			}
		}
	default:
		return l.start(ctx, state, epoch)
	}
	return l.settle(ctx, state, epoch, err)
}

// alreadyThere is for people who have pressed the same button at the same time.
func (l *listener) alreadyThere(ctx context.Context, state State, epoch int, seen *spotify.Playback) time.Duration {
	current := state.Queue[0]
	switch {
	case l.upcoming.isCurrent(current):
	case l.upcoming.isNext(current):
		l.advance(current)
	default:
		return l.start(ctx, state, epoch)
	}
	var err error
	l.last = none
	if drift := seen.Position - state.PositionAt(seen.At); drift.Abs() > startTolerance {
		err = l.seek(ctx, state)
	}
	return l.settle(ctx, state, epoch, err)
}

func (l *listener) advance(item Item) {
	l.before, l.previous = l.upcoming, l.upcoming.Current
	l.upcoming.advance(item)
}

// atBoundary tells whether the app is close to a change of songs.
func (l *listener) atBoundary() bool {
	left := time.Until(l.ends)
	return min(left, l.upcoming.Current.Track.Duration-left) < boundary
}

// hasLeft looks before a command whether the person has paused their app or
// chosen other music meanwhile. The command would overrule them.
func (l *listener) hasLeft(ctx context.Context) (Status, bool) {
	switch {
	case !l.following:
		return "", false
	case l.seenAt.IsZero(): // nobody has looked since the restart
	case !l.confirmed, time.Since(l.seenAt) < lookLasts, l.atBoundary():
		return "", false
	}
	seen, err := l.player.Playback(ctx)
	if err != nil || seen == nil {
		return "", false // the command fails as well
	}
	l.seenAt = time.Now()
	switch {
	case !seen.Playing:
		l.notReached(seen)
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
	l.seenAt = time.Now()
	wished := l.eager && time.Since(l.wishedAt) < wishLasts
	if !wished && seen != nil && seen.Playing && !playsAny(seen, state.Queue) {
		if l.quiet && seen.Track.ID != "" {
			return l.lead(ctx, state, epoch, seen, false) // they have just chosen it
		}
		// Pressing play must not replace what someone else is listening to.
		return l.stepAway(StatusElsewhere)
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
	l.following, l.confirmed, l.eager, l.lagging = true, false, false, false
	l.corrections, l.failures, l.lostSince, l.restSince = 0, 0, time.Time{}, time.Time{}
	l.nextCheck = time.Now().Add(settleTime)
	l.nextLook = l.nextCheck.Add(l.interval())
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
	l.before, l.previous = upcoming{}, l.upcoming.Current
	l.upcoming.load(songs)
	l.rest = nil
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

// interval is the time between two questions to the app. They ask in turns what
// it plays and what comes next.
func (l *listener) interval() time.Duration {
	return max(minInterval, time.Duration(l.room.people())*perPerson)
}

// lookAtQueue takes over the songs that the person has queued in their Spotify
// app. The room plays them when it is their turn.
func (l *listener) lookAtQueue(ctx context.Context, state State) {
	now := time.Now()
	l.nextLook = now.Add(2 * l.interval())
	if left := state.Remaining(now) - lastQueueLook; left > settleTime {
		l.nextLook = now.Add(min(2*l.interval(), left))
	}
	queue, err := l.player.Queue(ctx)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			l.log.Warn("could not read the queue in Spotify", "error", err)
			l.nextLook = now.Add(maxBackoff)
		}
		return
	}
	l.lookedAt = now
	if !plays(&spotify.Playback{Track: queue.Current}, l.upcoming.Current) {
		// The app is a moment ahead or behind, or the person has skipped the song.
		if l.confirmed {
			l.nextCheck = now
		}
		return
	}
	l.before = upcoming{}
	hidden := l.upcoming.Hidden
	queued, ok := l.upcoming.queuedIn(queue.Next)
	switch {
	case ok:
		l.takeQueued(ctx, queued)
		if l.upcoming.Own {
			l.extend(ctx, state, queue.Next[len(queued):])
		}
	case l.upcoming.Own && hidden && l.upcoming.Hidden:
		l.copyAgain(ctx, queue.Next)
	case !hidden && l.upcoming.Hidden:
		l.log.Info("the queue in Spotify does not contain the loaded songs", "songs", len(queue.Next))
	}
}

// lookNow waits until the listener has looked at the queue. It gives up when ctx
// ends, or at once if the app does not follow the room.
func (l *listener) lookNow(ctx context.Context) {
	if status := l.room.statusOf(l); status != StatusInSync && status != StatusSyncing {
		return
	}
	looked := make(chan struct{})
	select {
	case l.looks <- looked:
	case <-l.done:
		return
	case <-ctx.Done():
		return
	}
	select {
	case <-looked:
	case <-ctx.Done():
	}
}

func (l *listener) lookBeforeSkip(ctx context.Context) {
	state, now := l.room.now(), time.Now()
	current, ok := state.Current()
	if ok && l.following && !l.away && l.upcoming.isCurrent(current) && !now.Before(l.retryAt) && now.Sub(l.lookedAt) > freshLook {
		l.lookAtQueue(ctx, state)
	}
}

// takeQueued remembers the songs from the queue of the app and gives the new ones
// to the room.
func (l *listener) takeQueued(ctx context.Context, queued []spotify.Track) {
	missing, err := l.takeOverSongs(ctx, l.upcoming.newIn(queued))
	if err != nil {
		l.log.Error("could not take over songs from Spotify", "error", err)
		return // the next look finds them again
	}
	l.upcoming.setQueued(queued, missing)
}

// takeOverSongs returns the songs that do not fit yet.
func (l *listener) takeOverSongs(ctx context.Context, tracks []spotify.Track) (missing []spotify.Track, err error) {
	if len(tracks) == 0 {
		return nil, nil
	}
	added, err := l.room.Add(ctx, l.person.ID, tracks, FromSpotify)
	if err != nil && !errors.Is(err, ErrQueueFull) {
		return tracks, err
	}
	if added > 0 {
		l.log.Info("took over songs from Spotify", "found", len(tracks), "added", added)
	}
	return tracks[added:], nil
}

// check compares the Spotify app with the room. Then either the app follows the
// room or the room follows the person.
func (l *listener) check(ctx context.Context, state State, epoch int) time.Duration {
	seen, err := l.player.Playback(ctx)
	if err != nil {
		return l.fail(err)
	}
	current, now := state.Queue[0], time.Now()
	want := expectation{
		item: current, previous: l.previous, confirmed: l.confirmed, heard: l.heard == current.ID,
		ahead: l.ahead, lastLook: now.Sub(l.heardAt), tolerance: tolerance,
	}
	l.failures, l.seenAt = 0, now
	l.nextCheck = now.Add(2 * l.interval())
	if soon := now.Add(l.interval()); l.nextLook.Before(soon) {
		l.nextLook = soon
	}
	first := !l.confirmed
	if first && l.corrections == 0 {
		want.tolerance = startTolerance
	}
	if seen != nil {
		want.position, want.remaining = state.PositionAt(seen.At), state.Remaining(seen.At)
		l.seenOn(seen)
	}

	result, drift := judge(want, seen)
	if result == inSync || result == seek || result == restart {
		l.keepOrder(ctx, state, seen)
	}
	switch result {
	case inSync, seek:
		if first {
			l.log.Info("seen in Spotify", "after", l.last, "drift", drift.Round(time.Millisecond), "device", seen.Device.Type)
			if lead, learned := l.leads[l.last]; learned {
				l.leads[l.last] = min(max(0, lead-drift/2), maxLead)
			}
		}
		l.confirmed, l.attempts, l.doubts = true, 0, 0
		l.context, l.shuffled = seen.Context, seen.Shuffle
		l.ahead, l.heard, l.heardAt = drift, current.ID, now
		if result == inSync {
			l.corrections, l.lagging = 0, false
			l.show(StatusInSync, drift)
			break
		}
		if !first && !l.lagging {
			// The answer may be an old one, and a correction is audible.
			l.lagging = true
			l.nextCheck = now.Add(boundaryRetry)
			break
		}
		if err := l.seek(ctx, state); err != nil {
			return l.fail(err)
		}
		// Correcting again and again would be worse than the difference itself.
		l.confirmed, l.lagging = false, false
		l.corrections++
		l.nextCheck = time.Now().Add(backoff(settleTime, l.corrections-1))
		l.show(StatusSyncing, drift)
	case wait:
		l.nextCheck = now.Add(boundaryRetry)
	case movedByUser, chosenByUser:
		return l.lead(ctx, state, epoch, seen, false)
	case otherStart:
		if !l.confirmed && l.last != next {
			return l.tryAgain(ctx, state, epoch, seen) // our list comes before the queue of the app
		}
		return l.lead(ctx, state, epoch, seen, true)
	case restart:
		return l.tryAgain(ctx, state, epoch, seen)
	case pausedByUser:
		return l.leave(ctx, state, epoch, StatusPaused, seen)
	case playsOther:
		return l.leave(ctx, state, epoch, StatusElsewhere, seen)
	case deviceVanished:
		return l.vanished(ctx, state, epoch)
	}
	return time.Until(l.nextCheck)
}

func (l *listener) seenOn(seen *spotify.Playback) {
	l.deviceID = seen.Device.ID
	l.room.setDevice(l, seen.Device.Name)
}

// keepOrder turns off what changes the order of our songs. None of it is vital:
// if the next song is a wrong one, the next check notices it.
func (l *listener) keepOrder(ctx context.Context, state State, seen *spotify.Playback) {
	turnOff := l.player.PlayInOrder
	switch goesOn := len(state.Queue) > 1 && l.upcoming.isNext(state.Queue[1]); {
	case !seen.Shuffle && !seen.Repeat, l.upcoming.Own && l.upcoming.Hidden && !seen.Repeat:
		return // if they have just shuffled their playlist, the room takes that over
	case l.upcoming.Own && (goesOn || !seen.Shuffle):
		// They may shuffle their own playlist, as long as it is what the room plays.
		if !seen.Repeat {
			return
		}
		turnOff = l.player.StopRepeating
	case l.upcoming.Own:
		l.upcoming.Own, l.upcoming.Hidden = false, true // it goes on with other songs now
	}
	if err := turnOff(ctx); err != nil {
		l.log.Warn("could not turn off shuffle and repeat", "error", err)
	}
}

// tryAgain sends the songs once more, and gives up on one that does not play.
func (l *listener) tryAgain(ctx context.Context, state State, epoch int, seen *spotify.Playback) time.Duration {
	if l.attempts++; l.attempts <= maxAttempts {
		return l.start(ctx, state, epoch)
	}
	if !seen.Playing {
		return l.leave(ctx, state, epoch, StatusPaused, seen)
	}
	return l.skip(ctx, state.Queue[0], seen)
}

// skip pauses the app until the next song, because it plays another one each
// time. Some songs are not available in every country.
func (l *listener) skip(ctx context.Context, item Item, seen *spotify.Playback) time.Duration {
	if err := l.player.Pause(ctx); err != nil {
		return l.fail(err)
	}
	l.following, l.skipped, l.quiet = false, item.ID, false
	l.nextCheck = time.Now().Add(settleTime)
	l.upcoming.goTo(seen)
	l.show(StatusUnplayable, 0)
	return settleTime
}

// stepAway leaves the Spotify app alone until the person returns.
func (l *listener) stepAway(status Status) time.Duration {
	l.away, l.following, l.eager, l.epoch = true, false, false, -1
	l.quiet, l.nextCheck = status == StatusPaused, time.Now().Add(minRest)
	if status == StatusElsewhere {
		l.upcoming.forget() // replaced by their own music
	}
	l.show(status, 0)
	return minRest
}

// leave is for people who stop the music in their Spotify app. The others go on,
// and without any others the room waits.
func (l *listener) leave(ctx context.Context, state State, epoch int, status Status, seen *spotify.Playback) time.Duration {
	l.leftAt = seen.Position
	l.notReached(seen)
	position := state.PositionAt(seen.At)
	if plays(seen, state.Queue[0]) {
		position = seen.Position
	}
	l.stopRoom(ctx, state, epoch, position)
	return l.stepAway(status)
}

// notReached corrects the assumption that the app has gone on to the current song
// of the room, if it was stopped just before that.
func (l *listener) notReached(seen *spotify.Playback) {
	if l.before.Loaded != nil && !plays(seen, l.upcoming.Current) && plays(seen, l.before.Current) {
		l.upcoming = l.before
	}
}

func (l *listener) stopRoom(ctx context.Context, state State, epoch int, position time.Duration) {
	err := l.room.stopWithout(ctx, l, state, epoch, position)
	if err != nil && !errors.Is(err, errOthersListen) && !errors.Is(err, errOutdated) {
		l.log.Error("could not pause the room", "error", err)
	}
}

// vanished is for an app that was closed in the middle of a song.
func (l *listener) vanished(ctx context.Context, state State, epoch int) time.Duration {
	if l.confirmed {
		l.stopRoom(ctx, state, epoch, state.PositionAt(time.Now()))
	}
	return l.lost()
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
