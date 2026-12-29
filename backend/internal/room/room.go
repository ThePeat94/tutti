package room

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

const (
	saveTimeout  = 5 * time.Second
	queueTimeout = 1500 * time.Millisecond
)

var (
	ErrQueueFull   = errors.New("the queue is full")
	ErrUnknownItem = errors.New("the song is no longer in the queue")
	ErrNotInRoom   = errors.New("the person has left the room")

	errOutdated     = errors.New("the room has changed meanwhile")
	errOthersListen = errors.New("other people are still listening")
)

// Room is the shared state of one group. All changes go through its mutex.
type Room struct {
	Code string

	store Store
	log   *slog.Logger

	mu        sync.Mutex
	state     State
	epoch     int // counts the changes that every Spotify app has to follow at once
	listeners []*listener
	watchers  map[chan struct{}]struct{}
	songEnd   *time.Timer
}

func newRoom(code string, state State, store Store, log *slog.Logger) *Room {
	r := &Room{Code: code, state: state, store: store, log: log.With("room", code), watchers: map[chan struct{}]struct{}{}}
	r.songEnd = time.AfterFunc(untilSomething, r.songEnded)
	r.schedule()
	return r
}

// Source tells where the songs of a person come from.
type Source int

const (
	Picked       Source = iota // one by one
	FromPlaylist               // all at once
	FromSpotify                // the queue of the person's own app
)

type Listener struct {
	Person
	Status Status
	Drift  time.Duration
	Device string
}

type Snapshot struct {
	Code      string
	At        time.Time
	Playing   bool
	Position  time.Duration
	Queue     []Item
	Listeners []Listener
}

func (r *Room) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	snapshot := Snapshot{
		Code: r.Code, At: now, Playing: r.state.Playing, Position: r.state.clock(now),
		Queue: slices.Clone(r.state.Queue),
	}
	for _, l := range r.listeners {
		snapshot.Listeners = append(snapshot.Listeners, Listener{Person: l.person, Status: l.status, Drift: l.drift, Device: l.device})
	}
	return snapshot
}

// Watch signals every change. Several changes in a row may become one signal.
func (r *Room) Watch() (changes <-chan struct{}, stop func()) {
	watcher := make(chan struct{}, 1)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.watchers[watcher] = struct{}{}
	return watcher, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.watchers, watcher)
	}
}

// Play starts the music for everyone. The person who asks for it also gets it
// if they were away or listened to something else.
func (r *Room) Play(ctx context.Context, personID string) error {
	return r.change(ctx, func(s *State, now time.Time) error {
		r.requestLocked(personID, "")
		s.Play(now)
		return nil
	})
}

// PlayNow plays the first of these songs at once, for everyone, and adds the
// others. It returns how many of them fit.
func (r *Room) PlayNow(ctx context.Context, personID string, tracks []spotify.Track, from Source) (added int, err error) {
	items := newItems(personID, tracks, from)
	err = r.change(ctx, func(s *State, now time.Time) error {
		if !r.hasLocked(personID) {
			return ErrNotInRoom
		}
		r.requestLocked(personID, "")
		added = s.PlayNow(personID, items, now)
		return nil
	})
	return added, err
}

// Jump plays a song now that is waiting in the queue.
func (r *Room) Jump(ctx context.Context, personID, itemID string) error {
	return r.change(ctx, func(s *State, now time.Time) error {
		if !s.Jump(itemID, now) {
			return ErrUnknownItem
		}
		r.requestLocked(personID, "")
		return nil
	})
}

func (r *Room) Pause(ctx context.Context) error {
	return r.change(ctx, func(s *State, now time.Time) error {
		s.Pause(now)
		return nil
	})
}

// Skip does nothing if the song is over already. Two people who press the
// button at the same time therefore skip one song and not two. A song that
// someone has queued in Spotify a second ago already counts.
func (r *Room) Skip(ctx context.Context, itemID string) error {
	r.lookAtQueues(ctx)
	return r.change(ctx, func(s *State, now time.Time) error {
		if current, ok := s.Current(); !ok || current.ID != itemID {
			return ErrUnknownItem
		}
		s.Skip(now)
		return nil
	})
}

func (r *Room) Seek(ctx context.Context, itemID string, position time.Duration) error {
	return r.change(ctx, func(s *State, now time.Time) error {
		if current, ok := s.Current(); !ok || current.ID != itemID {
			return ErrUnknownItem
		}
		s.Seek(position, now)
		return nil
	})
}

// Add returns how many of the songs still fit into the queue of the person.
func (r *Room) Add(ctx context.Context, personID string, tracks []spotify.Track, from Source) (added int, err error) {
	return r.addItems(ctx, personID, newItems(personID, tracks, from))
}

func (r *Room) addItems(ctx context.Context, personID string, items []Item) (added int, err error) {
	err = r.change(ctx, func(s *State, _ time.Time) error {
		if !r.hasLocked(personID) {
			return ErrNotInRoom
		}
		if added = s.Add(personID, items); added == 0 && len(items) > 0 {
			return ErrQueueFull
		}
		return nil
	})
	return added, err
}

func newItems(personID string, tracks []spotify.Track, from Source) []Item {
	items := make([]Item, len(tracks))
	for i, track := range tracks {
		items[i] = Item{ID: rand.Text(), Track: track, AddedBy: personID, FromSpotify: from == FromSpotify, FromPlaylist: from == FromPlaylist}
	}
	return items
}

// hasLocked is false for people who have left while their songs were loading.
func (r *Room) hasLocked(personID string) bool {
	return slices.ContainsFunc(r.listeners, func(l *listener) bool { return l.person.ID == personID })
}

func (r *Room) Remove(ctx context.Context, personID, itemID string) error {
	return r.changeUpcoming(ctx, func(s *State) bool { return s.Remove(personID, itemID) })
}

func (r *Room) Move(ctx context.Context, personID, itemID string, position int) error {
	return r.changeUpcoming(ctx, func(s *State) bool { return s.Move(personID, itemID, position) })
}

func (r *Room) Shuffle(ctx context.Context, personID string) error {
	return r.changeUpcoming(ctx, func(s *State) bool { s.Shuffle(personID); return true })
}

func (r *Room) Clear(ctx context.Context, personID string) error {
	return r.changeUpcoming(ctx, func(s *State) bool { s.Clear(personID); return true })
}

func (r *Room) changeUpcoming(ctx context.Context, apply func(*State) (found bool)) error {
	return r.change(ctx, func(s *State, _ time.Time) error {
		if !apply(s) {
			return ErrUnknownItem
		}
		return nil
	})
}

// Rejoin brings a listener back to the current position.
func (r *Room) Rejoin(personID, deviceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requestLocked(personID, deviceID)
}

// Opened tells that someone looks at the page of the room. Tutti then looks at
// their Spotify app again, but if the room plays, they have to ask for the music.
func (r *Room) Opened(personID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.listeners {
		if l.person.ID == personID && l.status == StatusAsleep && !r.state.Playing {
			r.requestLocked(personID, "")
		}
	}
}

func (r *Room) loggedIn(personID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.listeners {
		if l.person.ID == personID && slices.Contains([]Status{StatusLoginExpired, StatusNotAllowed, StatusNoPremium}, l.status) {
			r.requestLocked(personID, "")
		}
	}
}

func (r *Room) requestLocked(personID, deviceID string) {
	for _, l := range r.listeners {
		if l.person.ID == personID {
			l.request = &request{deviceID: deviceID}
			l.poke()
		}
	}
}

// lookAtQueues waits a moment for the apps, but not for one that does not answer.
func (r *Room) lookAtQueues(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	r.mu.Lock()
	listeners := slices.Clone(r.listeners)
	r.mu.Unlock()
	var looking sync.WaitGroup
	for _, l := range listeners {
		looking.Go(func() { l.lookNow(ctx) })
	}
	looking.Wait()
}

// lead applies what someone has done in their Spotify app, unless the room has
// changed since it was observed. It returns the room after the change.
func (r *Room) lead(ctx context.Context, observed State, epoch int, apply func(*State, time.Time)) (State, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	err := r.changeLocked(ctx, func(s *State, now time.Time) error {
		if !r.isAtLocked(s, observed, epoch) {
			return errOutdated
		}
		apply(s, now)
		return nil
	})
	return r.state.clone(), r.epoch, err
}

func (r *Room) isAtLocked(s *State, observed State, epoch int) bool {
	expected, _ := observed.Current()
	current, _ := s.Current()
	return r.epoch == epoch && current.ID == expected.ID
}

// stopWithout pauses the room when l stops listening, so that the songs do not
// pass by unheard. It does nothing as long as anybody else listens.
func (r *Room) stopWithout(ctx context.Context, l *listener, observed State, epoch int, position time.Duration) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changeLocked(ctx, func(s *State, _ time.Time) error {
		if !r.isAtLocked(s, observed, epoch) {
			return errOutdated
		}
		for _, other := range r.listeners {
			if other != l && (other.status == StatusInSync || other.status == StatusSyncing) {
				return errOthersListen
			}
		}
		s.Playing, s.Position = false, position
		return nil
	})
}

func (r *Room) replacePlaylist(ctx context.Context, personID string, items []Item) error {
	return r.changeUpcoming(ctx, func(s *State) bool { s.ReplacePlaylist(personID, items); return true })
}

func (r *Room) change(ctx context.Context, apply func(*State, time.Time) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changeLocked(ctx, apply)
}

// changeLocked applies a wish to a copy, so that a failed save leaves the room as
// it was.
func (r *Room) changeLocked(ctx context.Context, apply func(*State, time.Time) error) error {
	now := time.Now()
	next := r.state.clone()
	next.Advance(now)
	before := next
	if err := apply(&next, now); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()
	if err := r.store.SaveRoom(ctx, r.Code, next); err != nil {
		return err
	}
	if !next.continues(before) {
		r.epoch++
	}
	r.setState(next)
	return nil
}

func (r *Room) songEnded() {
	r.mu.Lock()
	defer r.mu.Unlock()
	next := r.state.clone()
	if !next.Advance(time.Now()) {
		r.schedule()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	if err := r.store.SaveRoom(ctx, r.Code, next); err != nil {
		// The music goes on. The position follows from the clock anyway.
		r.log.Error("could not save the next song", "error", err)
	}
	r.setState(next)
}

func (r *Room) setState(next State) {
	r.state = next
	r.schedule()
	r.notify()
	for _, l := range r.listeners {
		l.poke()
	}
}

func (r *Room) schedule() {
	if r.state.Playing {
		r.songEnd.Reset(max(0, r.state.Remaining(time.Now())))
	} else {
		r.songEnd.Stop()
	}
}

func (r *Room) notify() {
	for watcher := range r.watchers {
		select {
		case watcher <- struct{}{}:
		default:
		}
	}
}

func (r *Room) observe(l *listener) (State, int, *request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wish := l.request
	l.request = nil
	return r.nowLocked(), r.epoch, wish
}

// now is what the room plays, without taking the wish of a listener.
func (r *Room) now() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.nowLocked()
}

// nowLocked is right even in the moment when a song has ended and the timer for
// it is not done yet.
func (r *Room) nowLocked() State {
	state := r.state.clone()
	state.Advance(time.Now())
	return state
}

func (r *Room) statusOf(l *listener) Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return l.status
}

func (r *Room) setStatus(l *listener, status Status, drift time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if l.status != status || l.drift != drift {
		l.status, l.drift = status, drift
		r.notify()
	}
}

func (r *Room) setDevice(l *listener, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if l.device != name {
		l.device = name
		r.notify()
	}
}

// join gets no wish after a restart of the server.
func (r *Room) join(ctx context.Context, person Person, player Player, saved []byte, wish *request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ctx, stop := context.WithCancel(ctx)
	l := &listener{
		person: person, room: r, player: player, log: r.log.With("listener", person.ID),
		stop: stop, done: make(chan struct{}), wake: make(chan struct{}, 1), looks: make(chan chan struct{}),
		status: StatusReady, request: wish, epoch: -1,
		leads: map[command]time.Duration{play: initialLead, seekTo: initialLead},
	}
	l.restore(saved, wish != nil, r.state, r.epoch)
	r.listeners = append(r.listeners, l)
	r.notify()
	go l.run(ctx)
}

// remove returns the listener after its goroutine has ended.
func (r *Room) remove(personID string) *listener {
	r.mu.Lock()
	index := slices.IndexFunc(r.listeners, func(l *listener) bool { return l.person.ID == personID })
	if index < 0 {
		r.mu.Unlock()
		return nil
	}
	l := r.listeners[index]
	r.listeners = slices.Delete(r.listeners, index, index+1)
	r.notify()
	r.mu.Unlock()

	l.stop()
	<-l.done
	return l
}

func (r *Room) people() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.listeners)
}
