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
	queued  []string // URIs
	missing []string // the queued ones that did not fit into the queue of the room
	played  string   // the last one that left queued, until a look confirms it
	hidden  bool     // our list is not in sight, so something else comes next
}

// listFor ends with a repeated song. It never plays, but it marks the end of
// our songs in the queue of the app, where songs that Spotify picks follow.
func listFor(queue []Item) []Item {
	songs := slices.Clone(queue[:min(len(queue), maxLoaded-1)])
	return append(songs, Item{Track: songs[len(songs)-1].Track})
}

func (u *upcoming) load(songs []Item) {
	u.current, u.loaded, u.index, u.hidden = songs[0], songs, 0, false
}

// forget is for apps that have been closed or that play something else now.
func (u *upcoming) forget() {
	u.current, u.loaded, u.index = Item{}, nil, 0
}

func (u *upcoming) isCurrent(item Item) bool {
	return u.loaded != nil && u.current.ID == item.ID
}

func (u *upcoming) isNext(item Item) bool {
	if u.loaded == nil || u.hidden {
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
		u.played, u.queued = u.queued[0], u.queued[1:]
		u.missing = without(u.missing, u.played)
		return true
	}
	u.index++
	return false
}

func (u *upcoming) knows(seen *spotify.Playback) bool {
	return playsAny(seen, u.loaded) || slices.Contains(u.queued, seen.Track.URI) || slices.Contains(u.queued, seen.LinkedTo)
}

// queuedIn returns the songs before the rest of our list. It gives up if the
// list is not there, because then the songs may come from anywhere: a long
// queue of the person, or an album that they have started.
func (u *upcoming) queuedIn(queue []spotify.Track) (queued []spotify.Track, ok bool) {
	if u.index+1 >= len(u.loaded) {
		return nil, false
	}
	defer func() { u.hidden = !ok && len(queue) > 0 }()
	rest := u.loaded[u.index+1:]
	for start := range queue {
		if !begins(queue[start:], rest) {
			continue
		}
		if !ok {
			queued, ok = queue[:start], true
		}
		// The list may begin at several places if someone has queued the song that
		// is next anyway. Then the place that fits the last look is the right one.
		if u.startsWithQueued(queue[:start]) {
			return queue[:start], true
		}
	}
	return queued, ok
}

// begins compares a few songs, enough to tell a queued one from the same one in
// the list.
func begins(queue []spotify.Track, list []Item) bool {
	for i := range min(len(queue), len(list), 3) {
		if !plays(&spotify.Playback{Track: queue[i]}, list[i]) {
			return false
		}
	}
	return true
}

func (u *upcoming) startsWithQueued(queue []spotify.Track) bool {
	if len(queue) < len(u.queued) {
		return false
	}
	for i, uri := range u.queued {
		if queue[i].URI != uri {
			return false
		}
	}
	return true
}

// taken returns the queued songs that the queue of the room has got.
func (u *upcoming) taken() []string {
	uris := slices.Clone(u.queued)
	for _, uri := range u.missing {
		uris = without(uris, uri)
	}
	return uris
}

// newIn returns the songs that the room has not got yet.
func (u *upcoming) newIn(queued []spotify.Track) []spotify.Track {
	known := append(u.taken(), u.played)
	var added []spotify.Track
	for _, track := range queued {
		if slices.Contains(known, track.URI) {
			known = without(known, track.URI)
		} else if track.ID != "" {
			added = append(added, track)
		}
	}
	return added
}

func (u *upcoming) setQueued(queued, missing []spotify.Track) (changed bool) {
	before := u.taken()
	u.queued, u.missing, u.played = urisOf(queued), urisOf(missing), ""
	return !slices.Equal(u.taken(), before)
}

func urisOf(tracks []spotify.Track) []string {
	uris := make([]string, len(tracks))
	for i, track := range tracks {
		uris[i] = track.URI
	}
	return uris
}

// without removes a song once, because someone may have queued it twice.
func without(uris []string, uri string) []string {
	if index := slices.Index(uris, uri); index >= 0 {
		return slices.Concat(uris[:index], uris[index+1:])
	}
	return uris
}
