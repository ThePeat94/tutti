// Package room keeps the shared queue of a room and makes the Spotify app of
// every listener follow it.
package room

import (
	"slices"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

const (
	// Commands need a moment to reach every Spotify app. Starting the clock
	// slightly later keeps the first notes of a song audible.
	startDelay = 600 * time.Millisecond
	maxQueue   = 500
)

type Item struct {
	ID      string        `json:"id"`
	Track   spotify.Track `json:"track"`
	AddedBy string        `json:"addedBy"`
}

// State is the queue and the clock of a room. The first item is the current
// song. Nobody has to press anything at the end of a song: the position follows
// from the time since the start.
type State struct {
	Playing  bool
	Position time.Duration // position at Since
	Since    time.Time
	Queue    []Item
}

func (s State) Current() (Item, bool) {
	if len(s.Queue) == 0 {
		return Item{}, false
	}
	return s.Queue[0], true
}

func (s State) PositionAt(now time.Time) time.Duration {
	return max(0, s.clock(now))
}

// clock is the position without a lower limit: negative before the start.
func (s State) clock(now time.Time) time.Duration {
	if !s.Playing {
		return s.Position
	}
	return s.Position + now.Sub(s.Since)
}

// Remaining is the time until the current song ends.
func (s State) Remaining(now time.Time) time.Duration {
	current, ok := s.Current()
	if !ok {
		return 0
	}
	return current.Track.Duration - s.clock(now)
}

// continues tells whether the music goes on as it did before.
func (s State) continues(before State) bool {
	current, _ := s.Current()
	previous, _ := before.Current()
	return current.ID == previous.ID && s.Playing == before.Playing && s.Position == before.Position && s.Since.Equal(before.Since)
}

// Advance drops the songs that have ended since the last change.
func (s *State) Advance(now time.Time) (changed bool) {
	for s.Playing && s.Remaining(now) <= 0 {
		ended := s.Queue[0].Track.Duration - s.Position
		s.Since = s.Since.Add(ended)
		s.Position = 0
		s.Queue = s.Queue[1:]
		s.Playing = len(s.Queue) > 0
		changed = true
	}
	return changed
}

func (s *State) Play(now time.Time) {
	if !s.Playing && len(s.Queue) > 0 {
		s.Playing, s.Since = true, now.Add(startDelay)
	}
}

func (s *State) Pause(now time.Time) {
	s.Position = s.PositionAt(now)
	s.Playing = false
}

func (s *State) Skip(now time.Time) {
	if len(s.Queue) == 0 {
		return
	}
	s.Queue = s.Queue[1:]
	s.Position, s.Since = 0, now.Add(startDelay)
	s.Playing = s.Playing && len(s.Queue) > 0
}

func (s *State) Seek(position time.Duration, now time.Time) {
	if current, ok := s.Current(); ok {
		s.Position, s.Since = min(max(0, position), current.Track.Duration), now.Add(startDelay)
	}
}

func (s *State) Add(items []Item) {
	free := max(0, maxQueue-len(s.Queue))
	s.Queue = append(s.Queue, items[:min(len(items), free)]...)
}

// upcoming finds a song that has not started yet.
func (s *State) upcoming(id string) int {
	index := slices.IndexFunc(s.Queue, func(item Item) bool { return item.ID == id })
	return max(0, index)
}

func (s *State) Remove(id string) (found bool) {
	index := s.upcoming(id)
	if index > 0 {
		s.Queue = slices.Delete(s.Queue, index, index+1)
	}
	return index > 0
}

func (s *State) PlayNext(id string) (found bool) {
	index := s.upcoming(id)
	if index > 0 {
		item := s.Queue[index]
		s.Queue = slices.Insert(slices.Delete(s.Queue, index, index+1), 1, item)
	}
	return index > 0
}

func (s State) clone() State {
	s.Queue = slices.Clone(s.Queue)
	return s
}
