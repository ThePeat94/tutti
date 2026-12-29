package room

import (
	"slices"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// upcoming knows what a Spotify app plays without further commands: first the
// songs that the person has queued themselves, then the list we have loaded.
type upcoming struct {
	Current Item     `json:"current"`
	Loaded  []Item   `json:"loaded"`
	Index   int      `json:"index"`   // of the last song that came from the list
	Queued  []string `json:"queued"`  // URIs
	Missing []string `json:"missing"` // the queued ones that did not fit into the queue of the room
	Played  string   `json:"played"`  // the last one that left Queued, until a look confirms it
	Hidden  bool     `json:"hidden"`  // our list is not in sight, so something else comes next
}

// listFor ends with a repeated song. It never plays, but it marks the end of
// our songs in the queue of the app, where songs that Spotify picks follow.
func listFor(queue []Item) []Item {
	songs := slices.Clone(queue[:min(len(queue), maxLoaded-1)])
	return append(songs, Item{Track: songs[len(songs)-1].Track})
}

func (u *upcoming) load(songs []Item) {
	u.Current, u.Loaded, u.Index, u.Hidden = songs[0], songs, 0, false
}

// forget is for apps that have been closed or that play something else now.
func (u *upcoming) forget() {
	u.Current, u.Loaded, u.Index = Item{}, nil, 0
}

func (u *upcoming) isCurrent(item Item) bool {
	return u.Loaded != nil && u.Current.ID == item.ID
}

func (u *upcoming) isNext(item Item) bool {
	if u.Loaded == nil || u.Hidden {
		return false
	}
	if len(u.Queued) > 0 {
		return u.Queued[0] == item.Track.URI
	}
	return u.Index+1 < len(u.Loaded) && u.Loaded[u.Index+1].ID == item.ID
}

func (u *upcoming) advance(item Item) {
	u.Current = item
	if len(u.Queued) > 0 {
		u.Played, u.Queued = u.Queued[0], u.Queued[1:]
		u.Missing = without(u.Missing, u.Played)
		return
	}
	u.Index++
}

// catchUp follows the list to a song that has begun while nobody was watching.
func (u *upcoming) catchUp(item Item) {
	if u.isCurrent(item) {
		return // it may come again in the list if it was queued in Spotify
	}
	for index := u.Index + 1; index < len(u.Loaded) && len(u.Queued) == 0; index++ {
		if u.Loaded[index].ID == item.ID {
			u.Current, u.Index = item, index
			return
		}
	}
}

func (u *upcoming) knows(seen *spotify.Playback) bool {
	if u.Loaded != nil && plays(seen, u.Current) {
		return true
	}
	return playsAny(seen, u.Loaded) || slices.Contains(u.Queued, seen.Track.URI) || slices.Contains(u.Queued, seen.LinkedTo)
}

// queuedIn returns the songs before the rest of our list. It gives up if the
// list is not there, because then the songs may come from anywhere: a long
// queue of the person, or an album that they have started.
func (u *upcoming) queuedIn(queue []spotify.Track) (queued []spotify.Track, ok bool) {
	if u.Index+1 >= len(u.Loaded) {
		return nil, false
	}
	defer func() { u.Hidden = !ok && len(queue) > 0 }()
	rest := u.Loaded[u.Index+1:]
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
	if len(queue) < len(u.Queued) {
		return false
	}
	for i, uri := range u.Queued {
		if queue[i].URI != uri {
			return false
		}
	}
	return true
}

// taken returns the queued songs that the queue of the room has got.
func (u *upcoming) taken() []string {
	uris := slices.Clone(u.Queued)
	for _, uri := range u.Missing {
		uris = without(uris, uri)
	}
	return uris
}

// newIn returns the songs that the room has not got yet.
func (u *upcoming) newIn(queued []spotify.Track) []spotify.Track {
	known := append(u.taken(), u.Played)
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

func (u *upcoming) setQueued(queued, missing []spotify.Track) {
	u.Queued, u.Missing, u.Played = urisOf(queued), urisOf(missing), ""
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
