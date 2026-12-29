// Package room keeps the shared queue of a room and makes the Spotify app of
// every listener follow it.
package room

import (
	"math/rand/v2"
	"slices"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

const (
	// Commands need a moment to reach every Spotify app. Starting the clock
	// slightly later keeps the first notes of a song audible.
	startDelay = 600 * time.Millisecond
	MaxSongs   = 100 // per person
)

type Item struct {
	ID      string        `json:"id"`
	Track   spotify.Track `json:"track"`
	AddedBy string        `json:"addedBy"`
	// FromSpotify is set for songs that the person has queued in their Spotify app.
	FromSpotify bool `json:"fromSpotify,omitempty"`
	// FromPlaylist is set for songs that came with a playlist. The ones that a
	// person has picked one by one come before them.
	FromPlaylist bool `json:"fromPlaylist,omitempty"`
}

// State is the queue and the clock of a room. The first item is the current
// song. After it, everyone who has added songs gets one turn after the other.
//
// Nobody has to press anything at the end of a song: the position follows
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

// PlayNow replaces the current song with the first of these songs. The others
// are added, and a playlist takes the place of the one before.
func (s *State) PlayNow(person string, items []Item, now time.Time) (added int) {
	if len(items) == 0 {
		return 0
	}
	s.Queue = append([]Item{items[0]}, s.Queue[min(1, len(s.Queue)):]...)
	if items[0].FromPlaylist {
		s.ReplacePlaylist(person, nil)
	}
	s.begin(now)
	return 1 + s.Add(person, items[1:])
}

// Jump plays an upcoming song now. The ones before it stay in the queue.
func (s *State) Jump(id string, now time.Time) (found bool) {
	index := slices.IndexFunc(s.Queue, func(item Item) bool { return item.ID == id })
	if index < 1 {
		return false
	}
	s.Queue[0] = s.Queue[index]
	s.Queue = slices.Delete(s.Queue, index, index+1)
	s.takeTurns()
	s.begin(now)
	return true
}

// Take replaces the current song by one that somebody's app plays already, and
// drops the songs that were skipped on the way there. More than one song in front
// means that the others come next.
func (s *State) Take(front []Item, skipped func(Item) bool, position time.Duration, at time.Time) {
	queue := slices.Clone(front)
	for _, item := range s.Queue[min(1, len(s.Queue)):] {
		again := slices.ContainsFunc(front, func(other Item) bool { return other.ID == item.ID })
		if !again && !skipped(item) {
			queue = append(queue, item)
		}
	}
	s.Queue = queue
	if len(front) == 1 {
		s.takeTurns()
	}
	s.Playing, s.Position, s.Since = true, position, at
}

func (s *State) begin(now time.Time) {
	s.Playing, s.Position, s.Since = true, 0, now.Add(startDelay)
}

// Add gives songs to a person, as far as they fit. First come the ones from the
// queue in Spotify, as in the app itself, then the ones that someone has picked,
// and then the ones of a playlist, whose end makes space for the others.
func (s *State) Add(person string, items []Item) (added int) {
	if len(items) > 0 && len(s.Queue) == 0 {
		s.Queue = items[:1:1]
		return 1 + s.Add(person, items[1:])
	}
	space := MaxSongs
	if current, ok := s.Current(); ok && current.AddedBy == person {
		space--
	}
	s.rearrange(person, func(own []Item) []Item {
		own = withoutQueued(own, items)
		place := len(own)
		if len(items) > 0 {
			if index := slices.IndexFunc(own, func(item Item) bool { return item.rank() > items[0].rank() }); index >= 0 {
				place = index
			}
		}
		for last := len(own) - 1; last >= place && len(own)+len(items) > space; last-- {
			if own[last].FromPlaylist {
				own = slices.Delete(own, last, last+1)
			}
		}
		added = min(len(items), max(0, space-len(own)))
		return slices.Insert(own, place, items[:added]...)
	})
	s.takeTurns()
	return added
}

func isFromPlaylist(item Item) bool { return item.FromPlaylist }

// withoutQueued removes songs of a playlist that the person wants to hear sooner.
func withoutQueued(own, items []Item) []Item {
	return slices.DeleteFunc(own, func(item Item) bool {
		return item.FromPlaylist && slices.ContainsFunc(items, func(other Item) bool {
			return other.FromSpotify && other.Track.URI == item.Track.URI
		})
	})
}

// rank is the place of new songs among the ones of the same person.
func (i Item) rank() int {
	switch {
	case i.FromSpotify:
		return 0
	case i.FromPlaylist:
		return 2
	}
	return 1
}

// ReplacePlaylist gives someone other songs instead of the ones of a playlist.
func (s *State) ReplacePlaylist(person string, items []Item) {
	s.rearrange(person, func(own []Item) []Item { return slices.DeleteFunc(own, isFromPlaylist) })
	s.Add(person, items)
}

// takeTurns sorts the upcoming songs. The order of the turns stays, and so does
// the order that everyone has chosen for their own songs.
func (s *State) takeTurns() {
	if len(s.Queue) == 0 {
		return
	}
	var turns []string
	songs := map[string][]Item{}
	for _, item := range s.Queue[1:] {
		if !slices.Contains(turns, item.AddedBy) {
			turns = append(turns, item.AddedBy)
		}
		songs[item.AddedBy] = append(songs[item.AddedBy], item)
	}
	if now := slices.Index(turns, s.Queue[0].AddedBy); now >= 0 {
		turns = append(slices.Delete(turns, now, now+1), s.Queue[0].AddedBy)
	}

	queue := make([]Item, 1, len(s.Queue))
	queue[0] = s.Queue[0]
	for len(queue) < len(s.Queue) {
		for _, person := range turns {
			if own := songs[person]; len(own) > 0 {
				queue, songs[person] = append(queue, own[0]), own[1:]
			}
		}
	}
	s.Queue = queue
}

// rearrange changes the upcoming songs of one person and leaves the turns of
// everyone else alone. Additional songs go to the end.
func (s *State) rearrange(person string, change func(own []Item) []Item) {
	if len(s.Queue) == 0 {
		return
	}
	var own []Item
	for _, item := range s.Queue[1:] {
		if item.AddedBy == person {
			own = append(own, item)
		}
	}
	own = change(own)
	queue := s.Queue[:1:1]
	for _, item := range s.Queue[1:] {
		if item.AddedBy != person {
			queue = append(queue, item)
		} else if len(own) > 0 {
			queue, own = append(queue, own[0]), own[1:]
		}
	}
	s.Queue = append(queue, own...)
}

// Remove takes out an upcoming song. Everyone only decides about their own.
func (s *State) Remove(person, id string) (found bool) {
	s.rearrange(person, func(own []Item) []Item {
		kept := slices.DeleteFunc(slices.Clone(own), func(item Item) bool { return item.ID == id })
		found = len(kept) < len(own)
		return kept
	})
	return found
}

// Move gives a song another position among the upcoming ones of the same person.
func (s *State) Move(person, id string, position int) (found bool) {
	s.rearrange(person, func(own []Item) []Item {
		index := slices.IndexFunc(own, func(item Item) bool { return item.ID == id })
		if found = index >= 0; !found {
			return own
		}
		item := own[index]
		own = slices.Delete(own, index, index+1)
		return slices.Insert(own, min(max(0, position), len(own)), item)
	})
	return found
}

// Clear removes all upcoming songs of one person.
func (s *State) Clear(person string) {
	s.rearrange(person, func([]Item) []Item { return nil })
}

// Shuffle mixes the upcoming songs of one person.
func (s *State) Shuffle(person string) {
	s.rearrange(person, func(own []Item) []Item {
		rand.Shuffle(len(own), func(i, j int) { own[i], own[j] = own[j], own[i] })
		return own
	})
}

func (s State) clone() State {
	s.Queue = slices.Clone(s.Queue)
	return s
}
