package room

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const (
	codeLength = 10
	maxPeople  = 5
	idleLimit  = 30 * 24 * time.Hour
)

var (
	ErrUnknownRoom = errors.New("this room does not exist")
	ErrRoomFull    = errors.New("the room is full")
)

// Stored is a room as the database knows it.
type Stored struct {
	Code    string
	State   State
	Members []Person
}

type Store interface {
	CreateRoom(ctx context.Context, code string) error
	SaveRoom(ctx context.Context, code string, state State) error
	Rooms(ctx context.Context) ([]Stored, error)
	DeleteIdleRooms(ctx context.Context, before time.Time) error
	SaveMember(ctx context.Context, personID, code string) error
	DeleteMember(ctx context.Context, personID string) error
	// SaveListener keeps what is known about someone's Spotify app, as JSON.
	SaveListener(ctx context.Context, personID string, saved []byte) error
	Listener(ctx context.Context, personID string) ([]byte, error)
}

// Manager knows all rooms and who is in them.
type Manager struct {
	ctx     context.Context
	store   Store
	players func(personID string) Player
	log     *slog.Logger

	joining sync.Mutex // one after the other, so that nobody is one too many

	mu     sync.Mutex
	rooms  map[string]*Room
	roomOf map[string]*Room
}

// Open continues all rooms where they would be now. The Spotify apps kept
// playing while the server was down, so there is nothing to catch up.
func Open(ctx context.Context, store Store, players func(personID string) Player, log *slog.Logger) (*Manager, error) {
	if err := store.DeleteIdleRooms(ctx, time.Now().Add(-idleLimit)); err != nil {
		return nil, err
	}
	stored, err := store.Rooms(ctx)
	if err != nil {
		return nil, err
	}
	m := &Manager{ctx: ctx, store: store, players: players, log: log, rooms: map[string]*Room{}, roomOf: map[string]*Room{}}
	for _, entry := range stored {
		entry.State.Advance(time.Now())
		r := newRoom(entry.Code, entry.State, store, log)
		m.rooms[entry.Code] = r
		for _, person := range entry.Members {
			saved, err := store.Listener(ctx, person.ID)
			if err != nil {
				return nil, err
			}
			m.roomOf[person.ID] = r
			r.join(ctx, person, players(person.ID), saved, nil)
		}
	}
	return m, nil
}

func (m *Manager) RoomOf(personID string) (*Room, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.roomOf[personID]
	return r, ok
}

func (m *Manager) Create(ctx context.Context, person Person) (*Room, error) {
	code := rand.Text()[:codeLength]
	if err := m.store.CreateRoom(ctx, code); err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.rooms[code] = newRoom(code, State{}, m.store, m.log)
	m.mu.Unlock()
	return m.Join(ctx, person, code)
}

// Join also leaves the previous room, because nobody can follow two rooms.
func (m *Manager) Join(ctx context.Context, person Person, code string) (*Room, error) {
	m.joining.Lock()
	defer m.joining.Unlock()
	m.mu.Lock()
	r, previous := m.rooms[code], m.roomOf[person.ID]
	m.mu.Unlock()
	switch {
	case r == nil:
		return nil, ErrUnknownRoom
	case r == previous:
		return r, nil
	case r.people() >= maxPeople:
		return nil, ErrRoomFull
	case previous != nil:
		if err := m.Leave(ctx, person.ID); err != nil {
			return nil, err
		}
	}

	saved, err := m.store.Listener(ctx, person.ID)
	if err != nil {
		return nil, err
	}
	if err := m.store.SaveMember(ctx, person.ID, code); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.roomOf[person.ID] == nil {
		m.roomOf[person.ID] = r
		r.join(m.ctx, person, m.players(person.ID), saved, &request{})
	}
	return r, nil
}

// Leave stops the music of this person and takes their upcoming songs along. The
// last one to leave pauses the room.
func (m *Manager) Leave(ctx context.Context, personID string) error {
	if err := m.store.DeleteMember(ctx, personID); err != nil {
		return err
	}
	m.mu.Lock()
	r := m.roomOf[personID]
	delete(m.roomOf, personID)
	m.mu.Unlock()
	if r == nil {
		return nil
	}

	if l := r.remove(personID); l != nil && l.following {
		if _, left := l.hasLeft(ctx); !left {
			if err := l.player.Pause(ctx); err != nil {
				l.log.Warn("could not pause after leaving", "error", err)
			}
		}
	}
	if r.people() == 0 {
		if err := r.Pause(ctx); err != nil {
			return err
		}
	}
	return r.Clear(ctx, personID)
}

// Returned continues after a new login if the old one was the problem. A login
// on one more device changes nothing.
func (m *Manager) Returned(personID string) {
	if r, ok := m.RoomOf(personID); ok {
		r.loggedIn(personID)
	}
}
