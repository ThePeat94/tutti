package room

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

var start = time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)

func song(id string, duration time.Duration) Item {
	return Item{ID: id, Track: spotify.Track{ID: id, URI: "spotify:track:" + id, Title: "Song " + id, Duration: duration}}
}

func queueIDs(s State) (ids string) {
	for _, item := range s.Queue {
		ids += item.ID
	}
	return ids
}

func playing(items ...Item) State {
	return State{Playing: true, Since: start, Queue: items}
}

func TestPositionStartsAfterTheDelay(t *testing.T) {
	s := State{Queue: []Item{song("a", time.Minute)}}
	s.Play(start)
	if got := s.PositionAt(start); got != 0 {
		t.Errorf("position at start = %s", got)
	}
	if got := s.PositionAt(start.Add(startDelay + 5*time.Second)); got != 5*time.Second {
		t.Errorf("position after 5 s = %s", got)
	}
}

func TestPauseKeepsThePosition(t *testing.T) {
	s := playing(song("a", time.Minute))
	s.Pause(start.Add(20 * time.Second))
	if got := s.PositionAt(start.Add(time.Hour)); got != 20*time.Second {
		t.Errorf("position = %s", got)
	}
}

func TestAdvanceSkipsEverythingThatEnded(t *testing.T) {
	s := playing(song("a", time.Minute), song("b", time.Minute), song("c", time.Minute))
	now := start.Add(2*time.Minute + 10*time.Second)
	if !s.Advance(now) || queueIDs(s) != "c" || s.PositionAt(now) != 10*time.Second {
		t.Errorf("queue %s at %s", queueIDs(s), s.PositionAt(now))
	}
	if s.Advance(now) {
		t.Error("nothing ended in the meantime")
	}
}

func TestAdvanceStopsAtTheEndOfTheQueue(t *testing.T) {
	s := playing(song("a", time.Minute))
	s.Advance(start.Add(time.Hour))
	if s.Playing || len(s.Queue) != 0 {
		t.Errorf("state = %+v", s)
	}
}

func TestSkipKeepsAPausedRoomPaused(t *testing.T) {
	s := State{Position: 30 * time.Second, Queue: []Item{song("a", time.Minute), song("b", time.Minute)}}
	s.Skip(start)
	if s.Playing || queueIDs(s) != "b" || s.PositionAt(start) != 0 {
		t.Errorf("state = %+v", s)
	}
}

func TestQueueChangesLeaveTheCurrentSongAlone(t *testing.T) {
	s := playing(song("a", time.Minute), song("b", time.Minute), song("c", time.Minute))
	if !s.Move("", "c", 0) || queueIDs(s) != "acb" {
		t.Errorf("queue = %s", queueIDs(s))
	}
	if !s.Remove("", "b") || queueIDs(s) != "ac" {
		t.Errorf("queue = %s", queueIDs(s))
	}
	if s.Remove("", "a") || s.Move("", "a", 1) || s.Remove("", "unknown") {
		t.Error("only upcoming songs can be changed")
	}
}

// add names the songs after the person: a1, a2 and so on.
func (s *State) add(person string, numbers ...string) {
	var items []Item
	for _, number := range numbers {
		item := song(person+number, time.Minute)
		item.AddedBy = person
		items = append(items, item)
	}
	s.Add(person, items)
}

func order(s State) string {
	var ids []string
	for _, item := range s.Queue {
		ids = append(ids, item.ID)
	}
	return strings.Join(ids, " ")
}

func TestEveryoneTakesTurns(t *testing.T) {
	var s State
	want := func(step, expected string) {
		t.Helper()
		if got := order(s); got != expected {
			t.Errorf("%s: queue = %s, want %s", step, got, expected)
		}
	}
	s.add("a", "1", "2", "3", "4")
	want("one person", "a1 a2 a3 a4")
	s.add("b", "1", "2")
	want("a second person", "a1 b1 a2 b2 a3 a4")
	s.add("c", "1", "2")
	want("a third person", "a1 b1 c1 a2 b2 c2 a3 a4")

	s.Skip(start)
	s.add("b", "3")
	want("the turns go on after a skip", "b1 c1 a2 b2 c2 a3 b3 a4")
	s.Remove("c", "c1")
	want("the turn stays when a song is removed", "b1 c2 a2 b2 a3 b3 a4")
	if !s.Move("a", "a4", 0) {
		t.Error("a4 was not found")
	}
	want("only the own songs move", "b1 c2 a4 b2 a2 b3 a3")
	if s.Move("a", "b3", 0) || s.Remove("a", "b3") {
		t.Error("a changed a song of b")
	}
	s.Move("a", "a4", 99)
	want("songs can go to the end", "b1 c2 a2 b2 a3 b3 a4")
	s.Clear("b")
	want("the others go on without b", "b1 c2 a2 a3 a4")
}

func TestShuffleOnlyMixesTheOwnSongs(t *testing.T) {
	var s State
	var numbers []string
	for number := range 50 {
		numbers = append(numbers, strconv.Itoa(number))
	}
	s.add("a", numbers...)
	s.add("b", "1", "2", "3")
	before := s.clone()
	s.Shuffle("a")

	if order(s) == order(before) {
		t.Error("nothing was mixed")
	}
	if s.Queue[0].ID != before.Queue[0].ID {
		t.Error("the current song was replaced")
	}
	for i, item := range before.Queue {
		if item.AddedBy == "b" && s.Queue[i].ID != item.ID {
			t.Errorf("song %d of b was moved", i)
		}
		if !slices.ContainsFunc(s.Queue, func(other Item) bool { return other.ID == item.ID }) {
			t.Errorf("%s is missing", item.ID)
		}
	}
}

func TestOnePersonCannotFillTheQueue(t *testing.T) {
	var s State
	if s.Add("a", make([]Item, maxSongs-1)) != maxSongs-1 {
		t.Error("the songs do not fit")
	}
	for i := range s.Queue {
		s.Queue[i].AddedBy = "a"
	}
	if added := s.Add("a", make([]Item, 5)); added != 1 {
		t.Errorf("added %d songs", added)
	}
	if added := s.Add("b", make([]Item, 5)); added != 5 {
		t.Errorf("added %d songs of somebody else", added)
	}
}
