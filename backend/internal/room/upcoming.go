package room

import (
	"slices"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// upcoming knows what a Spotify app plays without further commands: first the
// songs that the person has queued themselves, then the list we have loaded.
type upcoming struct {
	current Item
	loaded  []Item
	index   int      // of the last song that came from the list
	queued  []string // URIs, all of them are in the queue of the room already
}

// listFor ends with a repeated song. It never plays, but it marks the end of
// our songs in the queue of the app, where songs that Spotify picks follow.
func listFor(queue []Item) []Item {
	songs := slices.Clone(queue[:min(len(queue), maxLoaded-1)])
	return append(songs, Item{Track: songs[len(songs)-1].Track})
}

func (u *upcoming) load(songs []Item) {
	u.current, u.loaded, u.index = songs[0], songs, 0
}

// forget is for apps that have been closed or that play something else now.
func (u *upcoming) forget() {
	u.current, u.loaded, u.index = Item{}, nil, 0
}

func (u *upcoming) isCurrent(item Item) bool {
	return u.loaded != nil && u.current.ID == item.ID
}

func (u *upcoming) isNext(item Item) bool {
	if u.loaded == nil {
		return false
	}
	if len(u.queued) > 0 {
		return u.queued[0] == item.Track.URI
	}
	return u.index+1 < len(u.loaded) && u.loaded[u.index+1].ID == item.ID
}

// advance reports whether the song came from the queue of the person.
func (u *upcoming) advance(item Item) (fromQueue bool) {
	u.current = item
	if len(u.queued) > 0 {
		u.queued = u.queued[1:]
		return true
	}
	u.index++
	return false
}

func (u *upcoming) knows(seen *spotify.Playback) bool {
	return playsAny(seen, u.loaded) || slices.Contains(u.queued, seen.Track.URI) || slices.Contains(u.queued, seen.LinkedTo)
}

// queuedIn returns the songs before the rest of our list. It gives up if the
// list is not there, because then the songs may come from anywhere.
func (u *upcoming) queuedIn(queue []spotify.Track) (queued []spotify.Track, ok bool) {
	if u.index+1 >= len(u.loaded) {
		return nil, false
	}
	rest := u.loaded[u.index+1:]
	rest = rest[:min(len(rest), 3)] // enough to tell a queued song from the same one in the list
	for start := range queue {
		matches := true
		for i := 0; i < len(rest) && start+i < len(queue); i++ {
			if !plays(&spotify.Playback{Track: queue[start+i]}, rest[i]) {
				matches = false
				break
			}
		}
		if matches {
			return queue[:start], true
		}
	}
	return nil, false
}

// newIn returns the songs that were not queued at the last look.
func (u *upcoming) newIn(queued []spotify.Track) []spotify.Track {
	known := slices.Clone(u.queued)
	var added []spotify.Track
	for _, track := range queued {
		if index := slices.Index(known, track.URI); index >= 0 {
			known = slices.Delete(known, index, index+1)
		} else if track.ID != "" {
			added = append(added, track)
		}
	}
	return added
}

func (u *upcoming) setQueued(queued []spotify.Track) (changed bool) {
	uris := make([]string, len(queued))
	for i, track := range queued {
		uris[i] = track.URI
	}
	changed = !slices.Equal(uris, u.queued)
	u.queued = uris
	return changed
}
