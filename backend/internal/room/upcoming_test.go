package room

import (
	"strings"
	"testing"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

func tracks(ids string) (tracks []spotify.Track) {
	for _, id := range strings.Fields(ids) {
		tracks = append(tracks, lookup("spotify:track:"+id))
	}
	return tracks
}

func ids(tracks []spotify.Track) string {
	var ids []string
	for _, track := range tracks {
		ids = append(ids, track.ID)
	}
	return strings.Join(ids, " ")
}

// The app plays a, and our list goes on with b and c.
func TestSongsThatThePersonHasQueued(t *testing.T) {
	for name, test := range map[string]struct {
		known, played, seen string
		full                string // songs that the queue of the room had no space for
		queued, added       string
		hidden              bool
	}{
		"nothing":                          {seen: "b c c auto"},
		"a new song":                       {seen: "x b c c auto", queued: "x", added: "x"},
		"only the second one is new":       {known: "x", seen: "x y b c c auto", queued: "x y", added: "y"},
		"the same song twice":              {known: "x", seen: "x x b c c", queued: "x x", added: "x"},
		"a song that is in our list":       {seen: "c b c c", queued: "c", added: "c"},
		"it is next in our list anyway":    {known: "x b", seen: "x b b c c", queued: "x b"},
		"the app has not moved on yet":     {played: "x", seen: "x y b c c", queued: "x y", added: "y"},
		"there was no space for a song":    {known: "x y", full: "y", seen: "x y b c c", queued: "x y", added: "y"},
		"removed in the app":               {known: "x", seen: "b c c"},
		"our list is not in sight":         {known: "x", seen: "x y z", hidden: true},
		"no answer is not a different one": {known: "x", seen: ""},
	} {
		t.Run(name, func(t *testing.T) {
			var u upcoming
			u.load(listFor([]Item{{Track: tracks("a")[0]}, {Track: tracks("b")[0]}, {Track: tracks("c")[0]}}))
			u.setQueued(tracks(test.known), tracks(test.full))
			if test.played != "" {
				u.Played = tracks(test.played)[0].URI
			}
			queued, ok := u.queuedIn(tracks(test.seen))
			if ids(queued) != test.queued || u.Hidden != test.hidden || ok == (test.hidden || test.seen == "") {
				t.Errorf("queued = %q, hidden = %v, ok = %v", ids(queued), u.Hidden, ok)
			}
			if added := ids(u.newIn(queued)); added != test.added {
				t.Errorf("added = %q", added)
			}
		})
	}
}

func TestCatchingUpAfterARestart(t *testing.T) {
	item := func(id string) Item { return Item{ID: "item " + id, Track: tracks(id)[0]} }
	var u upcoming
	u.load(listFor([]Item{item("a"), item("b"), item("c")}))
	u.catchUp(item("b"))
	if !u.isCurrent(item("b")) || !u.isNext(item("c")) {
		t.Errorf("after one song: %+v", u)
	}

	// The person has queued c, which is in the list as well.
	u.setQueued(tracks("c"), nil)
	u.advance(item("c"))
	u.catchUp(item("c"))
	if queued, ok := u.queuedIn(tracks("c c auto")); len(queued) > 0 || !ok {
		t.Errorf("queued = %q, %v", ids(queued), ok)
	}
}

// Our list is a b c d. The app is at b, and the person has queued x in Spotify.
func TestWhereAnAppIs(t *testing.T) {
	for name, test := range map[string]struct {
		plays, next string
		own         bool
		want        place
		current     string // of the app
		goesOnWith  string // in our list
		queued      string
	}{
		"the same song":              {plays: "b", next: "x c d d auto", want: sameSong, current: "b", goesOnWith: "c", queued: "x"},
		"the queued one":             {plays: "x", next: "c d d auto", want: fromQueue, current: "x", goesOnWith: "c"},
		"queued a second ago":        {plays: "y", next: "c d d auto", want: newQueued, current: "y", goesOnWith: "c"},
		"one more is queued":         {plays: "x", next: "y c d d auto", want: fromQueue, current: "x", goesOnWith: "c", queued: "y"},
		"the next one of our list":   {plays: "c", next: "d d auto", want: ahead, current: "c", goesOnWith: "d"},
		"the last one":               {plays: "d", next: "d auto", want: ahead, current: "d", goesOnWith: "d"},
		"after the last one":         {plays: "d", next: "auto", want: ahead, current: "d"},
		"back":                       {plays: "a", next: "x b c d d auto", want: back, current: "a", goesOnWith: "b", queued: "x"},
		"further back than we know":  {plays: "p", next: "x b c d d auto", want: back, current: "p", goesOnWith: "b", queued: "x"},
		"another playlist":           {plays: "p", next: "x q r s", want: elsewhere, current: "b", goesOnWith: "c"},
		"our song in another list":   {plays: "c", next: "x q r s", want: elsewhere, current: "b", goesOnWith: "c"},
		"no answer about the next":   {plays: "c", want: ahead, current: "c", goesOnWith: "d"},
		"unknown and without answer": {plays: "p", want: elsewhere, current: "b", goesOnWith: "c"},
	} {
		t.Run(name, func(t *testing.T) {
			var u upcoming
			var list []Item
			for _, track := range tracks("a b c d") {
				list = append(list, Item{ID: track.ID, Track: track})
			}
			u.load(listFor(list))
			u.advance(list[1])
			u.setQueued(tracks("x"), nil)

			where, after, queued := u.locate(&spotify.Playback{Track: tracks(test.plays)[0]}, tracks(test.next))
			next := ""
			if after.Index+1 < len(after.Loaded) {
				next = after.Loaded[after.Index+1].Track.ID
			}
			if where != test.want || after.Current.Track.ID != test.current || next != test.goesOnWith || ids(queued) != test.queued {
				t.Errorf("place = %s, the app plays %q, then %q, queued = %q", where, after.Current.Track.ID, next, ids(queued))
			}
		})
	}
}
