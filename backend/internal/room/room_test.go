package room

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/fakespotify"
	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

type memoryStore struct {
	mu        sync.Mutex
	rooms     map[string]Stored
	listeners map[string][]byte
	fail      error
}

func (m *memoryStore) CreateRoom(_ context.Context, code string) error {
	return m.SaveRoom(nil, code, State{})
}

func (m *memoryStore) SaveRoom(_ context.Context, code string, state State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail == nil {
		m.rooms[code] = Stored{Code: code, State: state, Members: m.rooms[code].Members}
	}
	return m.fail
}

func (m *memoryStore) Rooms(context.Context) (rooms []Stored, err error) {
	for _, room := range m.rooms {
		rooms = append(rooms, room)
	}
	return rooms, nil
}

func (m *memoryStore) SaveMember(_ context.Context, id, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	room := m.rooms[code]
	room.Members = append(room.Members, Person{ID: id})
	m.rooms[code] = room
	return nil
}

func (m *memoryStore) SaveListener(_ context.Context, id string, saved []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail == nil {
		m.listeners[id] = saved
	}
	return m.fail
}

func (m *memoryStore) Listener(_ context.Context, id string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if saved, ok := m.listeners[id]; ok {
		return saved, nil
	}
	return []byte("{}"), nil
}

func (m *memoryStore) DeleteIdleRooms(context.Context, time.Time) error { return nil }
func (m *memoryStore) DeleteMember(context.Context, string) error       { return nil }

// party is a room with simulated Spotify apps. It runs in virtual time, so an
// evening of music takes milliseconds.
type party struct {
	*testing.T
	ctx     context.Context
	store   *memoryStore
	manager *Manager
	room    *Room
	players map[string]*fakespotify.Player
}

var phone = spotify.Device{ID: "phone", Name: "Phone", Type: "Smartphone"}

func startParty(t *testing.T, names ...string) *party {
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	p := &party{T: t, ctx: ctx, store: &memoryStore{rooms: map[string]Stored{}, listeners: map[string][]byte{}}, players: map[string]*fakespotify.Player{}}
	for i, name := range names {
		p.players[name] = &fakespotify.Player{Latency: time.Duration(200+500*i) * time.Millisecond, Lookup: lookup}
		p.players[name].Open(phone, true)
	}
	p.open()
	var err error
	if p.room, err = p.manager.Create(ctx, Person{ID: names[0]}); err != nil {
		t.Fatal(err)
	}
	for _, name := range names[1:] {
		if _, err := p.manager.Join(ctx, Person{ID: name}, p.room.Code); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func (p *party) open() {
	var err error
	p.manager, err = Open(p.ctx, p.store, func(id string) Player { return p.players[id] }, slog.New(slog.DiscardHandler))
	p.must(err)
}

// restart stops the server for a while. The apps play on.
func (p *party) restart(downtime time.Duration) {
	p.Helper()
	code := p.room.Code
	for name := range p.players {
		p.room.remove(name)
	}
	p.room.songEnd.Stop()
	p.after(downtime)
	p.open()
	p.room = p.manager.rooms[code]
}

// lookup gives every song a length of three minutes.
func lookup(uri string) spotify.Track {
	id := strings.TrimPrefix(uri, "spotify:track:")
	return song(id, 3*time.Minute).Track
}

func (p *party) must(err error) {
	p.Helper()
	if err != nil {
		p.Fatal(err)
	}
}

func (p *party) add(ids ...string) {
	p.Helper()
	var tracks []spotify.Track
	for _, id := range ids {
		tracks = append(tracks, lookup("spotify:track:"+id))
	}
	_, err := p.room.Add(p.ctx, "ada", tracks, Picked)
	p.must(err)
}

func (p *party) play()                 { p.Helper(); p.must(p.room.Play(p.ctx, "ada")) }
func (p *party) after(d time.Duration) { time.Sleep(d); synctest.Wait() }

func (p *party) itemID(trackID string) string {
	for _, item := range p.room.Snapshot().Queue {
		if item.Track.ID == trackID {
			return item.ID
		}
	}
	return ""
}

func (p *party) status(name string) Status {
	for _, l := range p.room.Snapshot().Listeners {
		if l.ID == name {
			return l.Status
		}
	}
	return ""
}

func (p *party) wantStatus(name string, want Status) {
	p.Helper()
	if got := p.status(name); got != want {
		p.Errorf("%s is %s, want %s", name, got, want)
	}
}

// wantTogether checks what really comes out of the simulated apps.
func (p *party) wantTogether(song string, within time.Duration, names ...string) {
	p.Helper()
	snapshot := p.room.Snapshot()
	if len(snapshot.Queue) == 0 || snapshot.Queue[0].Track.ID != song {
		p.Fatalf("the room does not play %s: %+v", song, snapshot.Queue)
	}
	for _, name := range names {
		seen, err := p.players[name].Playback(p.ctx)
		p.must(err)
		if seen == nil || !seen.Playing || seen.Track.ID != song {
			p.Errorf("%s does not hear %s: %+v", name, song, seen)
		} else if drift := seen.Position - snapshot.Position; drift.Abs() > within {
			p.Errorf("%s is off by %s", name, drift)
		}
	}
}

func (p *party) wantPaused(name string) {
	p.Helper()
	if seen, _ := p.players[name].Playback(p.ctx); seen != nil && seen.Playing {
		p.Errorf("%s still hears %s", name, seen.Track.Title)
	}
}

func inBubble(t *testing.T, names []string, scenario func(p *party)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) { scenario(startParty(t, names...)) })
}

func TestSongsFollowEachOtherWithoutCommands(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")
		p.wantStatus("ada", StatusInSync)
		p.wantStatus("ben", StatusInSync)
		for _, player := range p.players {
			player.Commands()
		}

		p.after(3 * time.Minute)
		p.wantTogether("b", time.Second, "ada", "ben")
		p.after(6 * time.Minute)
		p.wantTogether("d", time.Second, "ada", "ben")
		for name, player := range p.players {
			if commands := player.Commands(); len(commands) != 0 {
				t.Errorf("%s was interrupted by %v", name, commands)
			}
		}
	})
}

func TestSlowAppsAreAlignedByStartingThemEarlier(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ben"].Latency = 2 * time.Second
		p.add("a", "b", "c", "d")
		p.play()
		for _, next := range []string{"a", "b", "c"} {
			p.after(30 * time.Second)
			p.must(p.room.Skip(p.ctx, p.itemID(next)))
		}
		p.after(30 * time.Second)
		p.wantTogether("d", 500*time.Millisecond, "ada", "ben")
	})
}

func TestASongThatIsMissingInACountry(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ben"].Miss("b")
		p.add("a", "b", "c", "d")
		p.play()
		p.after(3*time.Minute + 30*time.Second)
		p.wantTogether("b", time.Second, "ada")
		p.wantStatus("ben", StatusUnplayable)
		p.players["ben"].Commands()
		p.after(2 * time.Minute)
		if got := p.players["ben"].Commands(); len(got) > 0 {
			t.Errorf("ben gets %v", got)
		}

		p.after(time.Minute)
		p.wantTogether("c", time.Second, "ada", "ben")
		p.wantStatus("ben", StatusInSync)
	})
}

func TestOwnMusicWhileASongIsMissing(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ben"].Miss("b")
		p.add("a", "b", "c", "d")
		p.play()
		p.after(4 * time.Minute)
		p.players["ben"].Choose(song("own", time.Hour).Track)
		p.after(30 * time.Second)
		p.must(p.room.Pause(p.ctx))
		p.after(5 * time.Second)
		p.play()
		p.after(2 * time.Minute)
		p.wantTogether("c", time.Second, "ada")
		p.wantStatus("ben", StatusElsewhere)
		p.wantHeard("own", 5*time.Second, "ben")
	})
}

func TestAMissingSongDoesNotCountForTheNextOne(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ben"].Miss("b")
		p.add("a", "b", "c", "d")
		p.play()
		for p.itemID("b") != "" {
			p.after(100 * time.Millisecond)
		}
		p.after(1500 * time.Millisecond)
		p.players["ben"].PressNext()
		p.after(30 * time.Second)
		p.wantTogether("c", time.Second, "ada", "ben")
	})
}

func TestTheLastSongIsMissingInACountry(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ben"].Miss("b")
		p.add("a", "b")
		p.play()
		p.after(3*time.Minute + 40*time.Second)
		if got := p.order(); got != "b" {
			t.Errorf("queue = %s", got) // Spotify picks a song, which nobody has queued
		}
		p.wantPaused("ben")
		p.wantStatus("ben", StatusUnplayable)

		p.add("c")
		p.after(3 * time.Minute)
		p.wantTogether("c", time.Second, "ada", "ben")
	})
}

func TestPausingInSpotifyOnlyAffectsOnePerson(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].PressPause()
		p.after(30 * time.Second)
		p.wantStatus("ben", StatusPaused)
		p.wantPaused("ben")
		p.wantTogether("a", time.Second, "ada")

		p.after(3 * time.Minute)
		p.wantPaused("ben")
		p.players["ben"].PressPlay()
		p.after(30 * time.Second)
		p.wantTogether("b", time.Second, "ada", "ben")
		p.wantStatus("ben", StatusInSync)
	})
}

func TestNobodyOverrulesAPauseInSpotify(t *testing.T) {
	for name, act := range map[string]func(p *party){
		"skip":  func(p *party) { p.must(p.room.Skip(p.ctx, p.itemID("a"))) },
		"seek":  func(p *party) { p.must(p.room.Seek(p.ctx, p.itemID("a"), 2*time.Minute)) },
		"pause": func(p *party) { p.must(p.room.Pause(p.ctx)); p.after(time.Second); p.play() },
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, []string{"ada", "ben"}, func(p *party) {
				p.add("a", "b", "c")
				p.play()
				p.after(40 * time.Second)
				p.players["ben"].PressPause()
				p.after(6 * time.Second) // the next look is not due yet
				act(p)
				p.after(30 * time.Second)
				p.wantPaused("ben")
				p.wantStatus("ben", StatusPaused)
			})
		})
	}
}

func TestAPauseCountsBeforeAChangedQueue(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.must(p.room.Remove(p.ctx, "ada", p.itemID("b"))) // so the apps need a new list
		p.after(2*time.Minute + 20*time.Second)
		p.players["ben"].PressPause()
		p.after(30 * time.Second)
		p.wantTogether("c", time.Second, "ada")
		p.wantPaused("ben")
	})
}

func TestSomeoneReturnsAfterALongPause(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		for i := range 25 {
			p.add(fmt.Sprint(i))
		}
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].PressPause()
		p.after(time.Hour)
		p.players["ben"].PressPlay()
		p.after(4 * time.Minute)
		p.wantStatus("ben", StatusInSync)
	})
}

func TestAnOutageDoesNotKeepAnyoneAway(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].PressPause()
		p.after(30 * time.Second)
		p.players["ben"].Fail(errors.New("connection refused"))
		p.after(time.Minute)
		p.wantStatus("ben", StatusPaused)

		p.players["ben"].Fail(nil)
		p.players["ben"].PressPlay()
		p.after(40 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")
	})
}

func TestOwnMusicIsNotReplaced(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		own := lookup("own")
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		p.must(p.room.Pause(p.ctx))
		p.after(time.Second)
		p.wantPaused("ben")

		p.players["ben"].Choose(own)
		p.play()
		p.after(20 * time.Second)
		p.wantStatus("ben", StatusElsewhere)
		if seen, _ := p.players["ben"].Playback(p.ctx); seen.Track.ID != own.ID {
			t.Errorf("ben hears %s", seen.Track.ID)
		}

		p.room.Rejoin("ben", "")
		p.after(20 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")
	})
}

func TestAnOldWishDoesNotReplaceOwnMusic(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ben"].Choose(lookup("own"))
		p.add("a", "b")
		p.after(2 * time.Minute) // since ben has joined
		p.play()
		p.after(10 * time.Second)
		p.wantStatus("ben", StatusElsewhere)

		p.manager.Returned("ben") // logged in on one more device
		p.after(10 * time.Second)
		p.wantStatus("ben", StatusElsewhere)
		p.wantTogether("a", time.Second, "ada")
	})
}

func TestReopenedAppContinues(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].Close()
		p.after(time.Minute)
		p.wantStatus("ben", StatusNoDevice)

		p.players["ben"].Open(phone, false)
		p.after(30 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")
	})
}

func TestAClosedAppHasTimeUntilTheMusicStartsAgain(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d", "e", "f", "g", "h")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].Close()
		p.after(15 * time.Minute)
		p.wantStatus("ben", StatusNoDevice)
		p.must(p.room.Pause(p.ctx))
		p.after(time.Second)
		p.wantStatus("ben", StatusReady)

		p.after(time.Hour)
		p.players["ben"].Open(phone, true)
		p.play()
		p.after(20 * time.Second)
		p.wantTogether("f", time.Second, "ada", "ben")
	})
}

func TestTheOnlyDeviceIsUsedForThePersonWhoAsks(t *testing.T) {
	inBubble(t, []string{"ada"}, func(p *party) {
		p.players["ada"].Open(phone, false)
		p.add("a")
		p.play()
		p.after(20 * time.Second)
		p.wantTogether("a", time.Second, "ada")
	})
}

func TestQueueChangesDoNotInterruptTheSong(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ada"].Commands()

		p.must(p.room.Remove(p.ctx, "ada", p.itemID("b")))
		p.add("d")
		p.must(p.room.Move(p.ctx, "ada", p.itemID("d"), 0))
		p.after(time.Minute)
		if commands := p.players["ada"].Commands(); len(commands) != 0 {
			t.Errorf("interrupted by %v", commands)
		}
		p.after(2 * time.Minute)
		p.wantTogether("d", time.Second, "ada", "ben")
		p.after(3 * time.Minute)
		p.wantTogether("c", time.Second, "ada", "ben")
	})
}

func TestARemovedSongIsNeverHeard(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.must(p.room.Remove(p.ctx, "ada", p.itemID("b")))
		for range 1700 {
			p.after(100 * time.Millisecond)
			for name, player := range p.players {
				if seen, _ := player.Playback(p.ctx); seen.Track.ID == "b" {
					t.Fatalf("%s hears the removed song", name)
				}
			}
		}
		p.wantTogether("c", time.Second, "ada", "ben")
	})
}

// order lists the upcoming songs of the room.
func (p *party) order() string {
	var ids []string
	for _, item := range p.room.Snapshot().Queue {
		ids = append(ids, item.Track.ID)
	}
	return strings.Join(ids, " ")
}

// wantHeard checks every second which songs really come out of the apps.
func (p *party) wantHeard(songs string, d time.Duration, names ...string) {
	p.Helper()
	heard := map[string][]string{}
	for range int(d / time.Second) {
		p.after(time.Second)
		for _, name := range names {
			seen, _ := p.players[name].Playback(p.ctx)
			if songs := heard[name]; seen != nil && seen.Playing && (len(songs) == 0 || songs[len(songs)-1] != seen.Track.ID) {
				heard[name] = append(songs, seen.Track.ID)
			}
		}
	}
	for _, name := range names {
		if got := strings.Join(heard[name], " "); got != songs {
			p.Errorf("%s hears %s, want %s", name, got, songs)
		}
	}
}

func TestSongsQueuedInSpotifyJoinTheRoom(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].AddToQueue(lookup("x"))
		p.players["ben"].AddToQueue(lookup("y"))
		p.after(30 * time.Second)
		if got := p.order(); got != "a x b y c" {
			t.Errorf("queue = %s", got)
		}

		p.wantHeard("a x b y c", 14*time.Minute+30*time.Second, "ada", "ben")
		p.wantPaused("ada")
		p.wantPaused("ben")
	})
}

func TestASongQueuedAtTheLastMomentIsNotLost(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(2*time.Minute + 57*time.Second)
		p.players["ben"].AddToQueue(lookup("x"))
		p.after(20 * time.Second)
		p.wantTogether("b", time.Second, "ada", "ben")
		if got := p.order(); got != "b x c" {
			t.Errorf("queue = %s", got)
		}
		p.after(3 * time.Minute)
		p.wantTogether("x", time.Second, "ada", "ben")
	})
}

func TestTheQueueInSpotifyDoesNotDisturbTheRoom(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].AddToQueue(lookup("x"))
		p.after(30 * time.Second)

		// Skipping in Spotify brings the song early, but only until the next look.
		p.players["ben"].PressNext()
		p.after(30 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")

		// A song that is removed in Tutti stays in Spotify, where nobody can remove it.
		p.players["ben"].AddToQueue(lookup("y"))
		p.after(30 * time.Second)
		p.must(p.room.Remove(p.ctx, "ben", p.itemID("y")))
		if got := p.order(); got != "a x b c d" {
			t.Errorf("queue = %s", got)
		}
		p.wantHeard("a x b c d", 13*time.Minute, "ada", "ben")
	})
}

func TestAnAppThatLagsBehindDoesNotQueueOurSongs(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.must(p.room.Seek(p.ctx, p.itemID("a"), 3*time.Minute-2200*time.Millisecond))
		p.after(time.Second)
		p.players["ben"].Jump(-2 * time.Second)
		p.after(30 * time.Second)
		if got := p.order(); got != "b c" {
			t.Errorf("queue = %s", got)
		}
	})
}

func TestALongQueueInSpotifyDoesNotDisturbTheRoom(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		for i := range 30 { // Spotify only shows 20 of them
			p.players["ben"].AddToQueue(lookup(fmt.Sprint(i)))
		}
		p.add("a", "b", "c")
		p.play()
		p.wantHeard("a b c", 8*time.Minute, "ada", "ben")
		if got := p.order(); got != "c" {
			t.Errorf("queue = %s", got)
		}
	})
}

func TestAQueuedSongThatPlaysIsNotOwnMusic(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].AddToQueue(lookup("x"))
		p.after(3 * time.Minute)
		p.wantTogether("x", time.Second, "ada", "ben")
		p.must(p.room.Skip(p.ctx, p.itemID("x")))
		p.after(20 * time.Second)
		p.wantTogether("b", time.Second, "ada", "ben")
	})
}

func TestSongsQueuedInSpotifyWaitForSpace(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d", "e", "f", "g", "h")
		var many []spotify.Track
		for i := range MaxSongs {
			many = append(many, lookup(fmt.Sprint(i)))
		}
		_, err := p.room.Add(p.ctx, "ben", many, Picked)
		p.must(err)
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].AddToQueue(lookup("x"))
		p.after(30 * time.Second)
		if p.itemID("x") != "" {
			t.Error("the queue holds more than it should")
		}

		p.must(p.room.Clear(p.ctx, "ben"))
		p.after(30 * time.Second)
		if got := p.order(); got != "a x b c d e f g h" {
			t.Errorf("queue = %s", got)
		}
		p.wantHeard("a x b c", 10*time.Minute, "ada", "ben")
	})
}

func TestAQueuedSongDoesNotReturnAfterItWasMissed(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].AddToQueue(lookup("x"))
		p.after(2*time.Minute + 25*time.Second)
		p.players["ben"].PressPause() // so x stays in the queue of his app
		p.after(2 * time.Minute)
		p.restart(5 * time.Second)
		p.room.Rejoin("ben", "")
		p.after(30 * time.Second)
		if got := p.order(); got != "x b c d" {
			t.Errorf("queue = %s", got)
		}
	})
}

func TestARestartDoesNotAddTheSameSongsAgain(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].AddToQueue(lookup("x"))
		p.after(30 * time.Second)
		p.restart(0)
		p.after(30 * time.Second)
		if got := p.order(); got != "a x b c" {
			t.Errorf("queue = %s", got)
		}
	})
}

func TestTheLastSongDoesNotStartOver(t *testing.T) {
	inBubble(t, []string{"ada"}, func(p *party) {
		p.add("a")
		p.play()
		p.after(170 * time.Second)
		for range 200 {
			p.after(100 * time.Millisecond)
			if seen, _ := p.players["ada"].Playback(p.ctx); seen.Playing && seen.Position < time.Minute {
				t.Fatalf("%s starts at the end", seen.Track.Title)
			}
		}
		p.wantStatus("ada", StatusReady)
	})
}

func TestPlayWhilePlayingDoesNotInterruptTheOthers(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].Commands()
		p.play()
		p.after(20 * time.Second)
		if commands := p.players["ben"].Commands(); len(commands) != 0 {
			t.Errorf("interrupted by %v", commands)
		}
	})
}

// An app that gets the list of songs again starts the current one over.
func TestChangesDoNotLoadTheSongsAgain(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(p *party)
		song   string
		want   []string
	}{
		{"seek", func(p *party) { p.must(p.room.Seek(p.ctx, p.itemID("a"), 2*time.Minute)) }, "a", []string{"seek"}},
		{"skip", func(p *party) { p.must(p.room.Skip(p.ctx, p.itemID("a"))) }, "b", []string{"next"}},
		{"play again", func(p *party) { p.play() }, "a", nil},
		{"pause and play", func(p *party) {
			p.must(p.room.Pause(p.ctx))
			p.after(time.Minute)
			p.play()
		}, "a", []string{"pause", "resume"}},
		{"seek during a pause", func(p *party) {
			p.must(p.room.Pause(p.ctx))
			p.after(time.Second)
			p.must(p.room.Seek(p.ctx, p.itemID("a"), 2*time.Minute))
			p.after(time.Second)
			p.play()
		}, "a", []string{"pause", "seek", "resume"}},
		{"pause and play in Spotify", func(p *party) {
			p.players["ada"].PressPause()
			p.after(30 * time.Second)
			p.players["ada"].PressPlay()
		}, "a", []string{"seek"}},
		{"own music and back", func(p *party) {
			p.players["ada"].Choose(lookup("own"))
			p.after(30 * time.Second)
			p.players["ada"].Choose(lookup("a"))
		}, "a", []string{"play"}},
		{"skip in an app that refuses it", func(p *party) {
			p.players["ada"].Refuses = []string{"next"}
			p.must(p.room.Skip(p.ctx, p.itemID("a")))
		}, "b", []string{"play"}},
		{"skip after the queue has changed", func(p *party) {
			p.must(p.room.Remove(p.ctx, "ada", p.itemID("b")))
			p.must(p.room.Skip(p.ctx, p.itemID("a")))
		}, "c", []string{"play"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			inBubble(t, []string{"ada"}, func(p *party) {
				p.add("a", "b", "c")
				p.play()
				p.after(30 * time.Second)
				p.players["ada"].Commands()
				test.change(p)
				p.after(20 * time.Second)
				if commands := p.players["ada"].Commands(); !slices.Equal(commands, test.want) {
					p.Errorf("commands = %v, want %v", commands, test.want)
				}
				p.wantTogether(test.song, time.Second, "ada")
				p.wantStatus("ada", StatusInSync)
			})
		})
	}
}

func (p *party) playNow(name string, from Source, ids ...string) {
	p.Helper()
	var tracks []spotify.Track
	for _, id := range ids {
		tracks = append(tracks, lookup("spotify:track:"+id))
	}
	added, err := p.room.PlayNow(p.ctx, name, tracks, from)
	p.must(err)
	if added != len(ids) {
		p.Errorf("added %d songs", added)
	}
}

func TestASongStartsAtOnceForEveryone(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.playNow("ada", Picked, "a")
		p.after(5 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")

		p.playNow("ben", FromPlaylist, "b", "c", "d")
		p.after(5 * time.Second)
		p.wantTogether("b", time.Second, "ada", "ben")
		p.must(p.room.Jump(p.ctx, "ada", p.itemID("d")))
		p.after(5 * time.Second)
		p.wantTogether("d", time.Second, "ada", "ben")
		p.after(3 * time.Minute)
		p.wantTogether("c", time.Second, "ada", "ben")

		p.must(p.room.Pause(p.ctx))
		p.after(time.Minute)
		p.playNow("ada", Picked, "c") // the same song again
		p.after(5 * time.Second)
		p.wantTogether("c", time.Second, "ada", "ben")
		if position := p.room.Snapshot().Position; position > 10*time.Second {
			p.Errorf("the song goes on at %s", position)
		}
	})
}

func TestWhoeverChoosesASongHearsIt(t *testing.T) {
	inBubble(t, []string{"ada", "ben", "cleo"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(10 * time.Second)
		p.players["ben"].PressPause()
		p.players["cleo"].PressPause()
		p.after(time.Minute)
		p.wantStatus("ben", StatusPaused)

		p.playNow("ben", Picked, "x")
		p.after(10 * time.Second)
		p.wantTogether("x", time.Second, "ada", "ben")
		p.wantStatus("cleo", StatusPaused)
		p.must(p.room.Jump(p.ctx, "cleo", p.itemID("c")))
		p.after(10 * time.Second)
		p.wantTogether("c", time.Second, "ada", "ben", "cleo")
	})
}

func TestTwoPeopleSkipOneSong(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(10 * time.Second)
		current := p.itemID("a")
		p.must(p.room.Skip(p.ctx, current))
		if err := p.room.Skip(p.ctx, current); !errors.Is(err, ErrUnknownItem) {
			t.Errorf("second skip: %v", err)
		}
		p.after(10 * time.Second)
		p.wantTogether("b", time.Second, "ada", "ben")
	})
}

func TestSkippingAtTheEndSkipsOneSong(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].Jump(1500 * time.Millisecond) // ahead of the room
		for p.room.Snapshot().Position < 179*time.Second {
			p.after(100 * time.Millisecond)
		}
		p.must(p.room.Skip(p.ctx, p.itemID("a")))
		p.wantHeard("b", time.Minute, "ada", "ben")
		p.wantTogether("b", time.Second, "ada", "ben")
	})
}

func TestMusicStopsAtTheEndOfTheQueue(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a")
		p.play()
		p.after(4 * time.Minute)
		p.wantPaused("ada")
		p.wantPaused("ben")
		p.wantStatus("ada", StatusReady)
	})
}

func TestLargeDriftIsCorrectedOnce(t *testing.T) {
	inBubble(t, []string{"ada"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		p.players["ada"].Commands()
		p.players["ada"].Jump(-10 * time.Second)
		p.after(time.Minute)
		if commands := p.players["ada"].Commands(); !slices.Equal(commands, []string{"seek"}) {
			t.Errorf("commands = %v", commands)
		}
		p.wantTogether("a", time.Second, "ada")
	})
}

func TestShuffleIsTurnedOff(t *testing.T) {
	inBubble(t, []string{"ada"}, func(p *party) {
		p.players["ada"].TurnOnShuffle()
		p.add("a", "b")
		p.play()
		p.after(20 * time.Second)
		if seen, _ := p.players["ada"].Playback(p.ctx); seen.Shuffle {
			t.Error("shuffle is still on")
		}

		p.players["ada"].Choose(lookup("own"))
		p.players["ada"].TurnOnShuffle()
		p.after(30 * time.Second)
		if seen, _ := p.players["ada"].Playback(p.ctx); !seen.Shuffle {
			t.Error("shuffle was turned off in the own music")
		}
	})
}

func TestMusicGoesOnIfShuffleCannotBeTurnedOff(t *testing.T) {
	inBubble(t, []string{"ada"}, func(p *party) {
		p.players["ada"].TurnOnShuffle()
		p.players["ada"].Refuses = []string{"order"}
		p.add("a", "b")
		p.play()
		p.wantHeard("a b", 4*time.Minute, "ada")
		p.wantStatus("ada", StatusInSync)
	})
}

func TestMusicSurvivesARateLimit(t *testing.T) {
	inBubble(t, []string{"ada"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ada"].Fail(&spotify.RateLimitError{Until: time.Now().Add(4 * time.Minute)})
		p.after(3 * time.Minute)
		p.players["ada"].Fail(nil)
		p.wantTogether("b", time.Second, "ada")
		p.after(3 * time.Minute)
		p.wantTogether("c", time.Second, "ada")
		p.wantStatus("ada", StatusInSync)
	})
}

func TestExpiredLoginWaitsForANewOne(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].Fail(spotify.ErrLoginExpired)
		p.after(30 * time.Second)
		p.wantStatus("ben", StatusLoginExpired)
		p.wantStatus("ada", StatusInSync)

		p.players["ben"].Fail(nil)
		p.manager.Returned("ben")
		p.after(20 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")
	})
}

func TestFailedSaveChangesNothing(t *testing.T) {
	inBubble(t, []string{"ada"}, func(p *party) {
		p.add("a")
		p.store.fail = errors.New("database is down")
		if err := p.room.Play(p.ctx, "ada"); err == nil || p.room.Snapshot().Playing {
			t.Errorf("playing = %v, %v", p.room.Snapshot().Playing, err)
		}
	})
}

func TestRestartContinuesWhereTheMusicIs(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(time.Minute)
		p.restart(3 * time.Minute)
		p.after(20 * time.Second)
		p.wantTogether("b", time.Second, "ada", "ben")
	})
}

func TestARestartBetweenTwoSongs(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].Jump(-2 * time.Second)
		for p.room.Snapshot().Position < 176*time.Second {
			p.after(100 * time.Millisecond)
		}
		p.restart(5 * time.Second)
		p.after(20 * time.Second)
		p.wantTogether("b", tolerance, "ada", "ben")
		if got := p.players["ada"].Commands(); len(got) != 1 {
			t.Errorf("ada gets %v", got)
		}
	})
}

func TestARestartDoesNotStartAPausedApp(t *testing.T) {
	inBubble(t, []string{"ada", "ben", "cleo"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].PressPause()
		p.players["cleo"].Close()
		p.after(30 * time.Second)
		p.restart(5 * time.Second)
		p.players["cleo"].Open(phone, true)
		p.after(20 * time.Second)
		p.wantTogether("a", time.Second, "ada", "cleo")
		p.wantPaused("ben")
		p.wantStatus("ben", StatusPaused)

		p.must(p.room.Pause(p.ctx))
		p.restart(5 * time.Second)
		p.play()
		p.after(20 * time.Second)
		p.wantPaused("ben")

		p.players["ben"].PressPlay()
		p.after(20 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")
	})
}

// The apps still have the list from before the change when the song ends.
func TestARestartWhileTheQueueHasChanged(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a")
		p.play()
		p.after(30 * time.Second)
		p.add("b", "c")
		p.after(2*time.Minute + 27*time.Second)
		p.restart(5 * time.Second)
		p.after(20 * time.Second)
		p.wantTogether("b", time.Second, "ada", "ben")

		p.must(p.room.Remove(p.ctx, "ada", p.itemID("c")))
		p.add("d")
		p.after(2*time.Minute + 32*time.Second)
		p.restart(5 * time.Second)
		p.after(20 * time.Second)
		p.wantTogether("d", time.Second, "ada", "ben")
	})
}

func TestTheLastSongEndsDuringARestart(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a")
		p.play()
		p.after(2*time.Minute + 57*time.Second)
		p.players["ben"].Choose(song("own", time.Hour).Track)
		p.restart(5 * time.Second)
		p.after(20 * time.Second)
		p.wantPaused("ada")
		p.wantHeard("own", 5*time.Second, "ben")
	})
}

func TestPausingRightAfterARestart(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(time.Minute)
		p.players["ben"].Fail(errors.New("502 Bad Gateway"))
		p.restart(5 * time.Second)
		p.after(time.Second)
		p.players["ben"].Fail(nil)
		p.must(p.room.Pause(p.ctx))
		p.after(20 * time.Second)
		p.wantPaused("ben")
		p.wantStatus("ben", StatusReady)
	})
}

func TestARestartWhileTheLastSongIsMissing(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ben"].Miss("b")
		p.add("a", "b")
		p.play()
		p.after(4 * time.Minute)
		p.restart(5 * time.Second)
		p.after(5 * time.Second)
		p.wantStatus("ben", StatusUnplayable)
		p.add("c")
		p.after(3 * time.Minute)
		p.wantTogether("c", time.Second, "ada", "ben")
	})
}

func TestARoomHoldsFivePeople(t *testing.T) {
	inBubble(t, []string{"ada", "ben", "cleo", "dan", "eve"}, func(p *party) {
		p.players["finn"] = &fakespotify.Player{Lookup: lookup}
		if _, err := p.manager.Join(p.ctx, Person{ID: "finn"}, p.room.Code); !errors.Is(err, ErrRoomFull) {
			t.Errorf("join: %v", err)
		}
		p.must(p.manager.Leave(p.ctx, "eve"))
		if _, err := p.manager.Join(p.ctx, Person{ID: "finn"}, p.room.Code); err != nil {
			t.Errorf("join after someone left: %v", err)
		}
	})
}

func TestLeavingStopsTheMusic(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		_, err := p.room.Add(p.ctx, "ben", []spotify.Track{lookup("spotify:track:x")}, Picked)
		p.must(err)
		p.play()
		p.after(30 * time.Second)
		p.must(p.manager.Leave(p.ctx, "ben"))
		if got := p.order(); got != "a b" {
			t.Errorf("queue = %s", got)
		}
		p.wantPaused("ben")
		p.wantTogether("a", time.Second, "ada")
		if _, err := p.room.PlayNow(p.ctx, "ben", []spotify.Track{lookup("y")}, Picked); !errors.Is(err, ErrNotInRoom) {
			p.Errorf("error = %v", err)
		}
		if _, err := p.room.Add(p.ctx, "ben", []spotify.Track{lookup("y")}, Picked); !errors.Is(err, ErrNotInRoom) {
			t.Errorf("add after leaving: %v", err)
		}

		p.must(p.manager.Leave(p.ctx, "ada"))
		if p.room.Snapshot().Playing {
			t.Error("an empty room still plays")
		}
	})
}
