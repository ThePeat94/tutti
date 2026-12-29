package room

import (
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
	if !s.PlayNext("c") || queueIDs(s) != "acb" {
		t.Errorf("queue = %s", queueIDs(s))
	}
	if !s.Remove("b") || queueIDs(s) != "ac" {
		t.Errorf("queue = %s", queueIDs(s))
	}
	if s.Remove("a") || s.PlayNext("a") || s.Remove("unknown") {
		t.Error("only upcoming songs can be changed")
	}
}

func TestQueueHasALimit(t *testing.T) {
	var s State
	s.Add(make([]Item, maxQueue-1))
	s.Add(make([]Item, 5))
	if len(s.Queue) != maxQueue {
		t.Errorf("%d songs", len(s.Queue))
	}
}
