package room

import (
	"slices"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// enoughSongs in a row are no coincidence.
const enoughSongs = 3

// upcoming knows what a Spotify app plays without further commands: first the
// songs that the person has queued themselves, then the list we have loaded.
type upcoming struct {
	Current Item     `json:"current"`
	Loaded  []Item   `json:"loaded"`
	Index   int      `json:"index"`   // of the last song that came from the list
	Queued  []string `json:"queued"`  // URIs
	Missing []string `json:"missing"` // the queued ones that did not fit into the queue of the room
	Played  string   `json:"played"`  // the last one that left Queued, until a look confirms it
	Hidden  bool     `json:"hidden"`  // the list is not in sight, so something else comes next
	Own     bool     `json:"own"`     // the person has started the list, and we only know a part of it
}

// listFor ends with a repeated song. It never plays, but it marks the end of
// our songs in the queue of the app, where songs that Spotify picks follow.
func listFor(queue []Item) []Item {
	songs := slices.Clone(queue[:min(len(queue), maxLoaded-1)])
	return append(songs, Item{Track: songs[len(songs)-1].Track})
}

func (u *upcoming) load(songs []Item) {
	u.Current, u.Loaded, u.Index, u.Hidden, u.Own = songs[0], songs, 0, false, false
}

// copy is for a list that the person has started in their app themselves.
func (u *upcoming) copy(songs []Item) {
	u.load(songs)
	u.Own = true
}

// forget is for apps that have been closed or that play something else now.
func (u *upcoming) forget() {
	u.Current, u.Loaded, u.Index, u.Own = Item{}, nil, 0, false
}

// goTo follows the app to a song of the list. It forgets the list if that song is
// not part of it.
func (u *upcoming) goTo(seen *spotify.Playback) {
	for index := u.Index; index < len(u.Loaded); index++ {
		if plays(seen, u.Loaded[index]) {
			u.Current, u.Index = u.Loaded[index], index
			return
		}
	}
	u.forget()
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

type place string

const (
	elsewhere place = "elsewhere" // not in our list, so the person has started something else
	sameSong  place = "same song"
	ahead     place = "ahead"      // later in our list
	back      place = "back"       // earlier in our list
	fromQueue place = "queue"      // queued in Spotify, as we know
	newQueued place = "new queued" // queued in Spotify, unknown so far
)

// locate finds out where in our list an app is, from the song that it plays and
// the ones that come next. The same song may also be part of other lists, so the
// next ones have to fit. The result knows how the app goes on from there.
func (u upcoming) locate(seen *spotify.Playback, next []spotify.Track) (place, upcoming, []spotify.Track) {
	if u.Loaded == nil {
		return elsewhere, u, nil
	}
	if plays(seen, u.Current) {
		same := u
		queued, fits := same.goesOnWith(next)
		if fits || u.Index+2 != len(u.Loaded) || u.Own {
			return sameSong, same, queued
		}
	}
	for i, uri := range u.Queued {
		if uri != seen.Track.URI && uri != seen.LinkedTo {
			continue
		}
		after := u
		after.Current, after.Queued, after.Played = Item{Track: seen.Track}, u.Queued[i+1:], ""
		if queued, fits := after.goesOnWith(next); fits {
			return fromQueue, after, queued
		}
	}
	at := func(index int) (upcoming, []spotify.Track, bool) {
		after := u
		after.Current, after.Index, after.Played = u.Loaded[index], index, ""
		if !plays(seen, after.Current) {
			return after, nil, false
		}
		queued, fits := after.goesOnWith(next)
		return after, queued, fits
	}
	for index := u.Index + 1; index < len(u.Loaded); index++ {
		if after, queued, fits := at(index); fits {
			return ahead, after, queued
		}
	}
	for index := u.Index; index >= 0; index-- {
		if after, queued, fits := at(index); fits {
			return back, after, queued
		}
	}
	after := u
	if queued, ok := after.queuedIn(next); ok {
		if last := len(queued) - 1; last >= 0 && plays(&spotify.Playback{Track: queued[last]}, u.Loaded[u.Index]) {
			// The current song comes again, so this is a place in their playlist that is
			// further back than the part we know.
			known := 0
			if u.startsWithQueued(queued) {
				known = len(u.Queued)
			}
			var earlier []Item
			for _, track := range append([]spotify.Track{seen.Track}, queued[known:last]...) {
				earlier = append(earlier, Item{Track: track})
			}
			after.Loaded, after.Current, after.Played = slices.Insert(slices.Clone(u.Loaded), u.Index, earlier...), earlier[0], ""
			return back, after, queued[:known]
		}
		after.Current, after.Played = Item{Track: seen.Track}, ""
		return newQueued, after, queued
	}
	return elsewhere, u, nil
}

// goesOnWith tells whether the rest of our list comes next. Without an answer
// from the app, nothing speaks against it.
func (u *upcoming) goesOnWith(next []spotify.Track) (queued []spotify.Track, fits bool) {
	if len(next) == 0 || u.Index+1 >= len(u.Loaded) {
		return nil, true
	}
	return u.queuedIn(next)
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
// the list. The end of another playlist may look like the beginning of ours, so
// fewer songs are not enough.
func begins(queue []spotify.Track, list []Item) bool {
	enough := min(len(list), enoughSongs)
	if len(queue) < enough {
		return false
	}
	for i := range enough {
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
	if u.Index+1 < len(u.Loaded) && u.Current.ID != "" && u.Loaded[u.Index+1].ID == u.Current.ID {
		// The app shows the current song once more. That may be the one in our list or
		// the one that the person has queued.
		u.Played = u.Current.Track.URI
	}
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
