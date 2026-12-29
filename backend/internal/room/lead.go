package room

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// playlistRest is the part of a playlist that the queue of the app did not show.
type playlistRest struct {
	uri      string
	shuffled bool
	after    spotify.Track
}

// watch waits for what the person does in their Spotify app while it does not
// follow the room: because the room is paused, or because they have left. Music
// only counts if it has begun after a silence. Otherwise it is their own, from
// before. The longer nothing happens, the less often it looks.
func (l *listener) watch(ctx context.Context, state State, epoch int) time.Duration {
	now, status := time.Now(), l.room.statusOf(l)
	if l.away && status != StatusPaused && status != StatusElsewhere {
		return untilSomething
	}
	if l.restSince.IsZero() {
		l.restSince = now
	}
	since := now.Sub(l.restSince)
	switch {
	case since > restLimit:
		// Whoever plays music on their own the next day does not mean the room.
		l.away, l.epoch = true, -1
		l.show(StatusAsleep, 0)
		return untilSomething
	case now.Before(l.nextCheck):
		return l.nextCheck.Sub(now)
	}

	interval := min(max(minRest, l.interval())+since/60, maxRest)
	l.nextCheck = now.Add(interval)
	seen, err := l.player.Playback(ctx)
	if err != nil {
		return l.fail(err)
	}
	l.failures = 0
	if seen == nil || !seen.Playing || seen.Track.ID == "" {
		l.quiet, l.pauses = true, 0
		return interval
	}
	_, any := state.Current()
	ours := l.upcoming.knows(seen) || playsAny(seen, state.Queue)
	switch {
	case l.skipped != "" && ours:
		return interval // it goes on with the song after the one that is missing
	case state.Playing && ours:
		l.away, l.following, l.confirmed, l.deviceID, l.epoch = false, true, false, seen.Device.ID, -1
		return 0
	case ours && !l.quiet && l.pauses > 0 && l.pauses < maxPauses:
		if err := l.player.Pause(ctx); err != nil {
			return l.fail(err)
		}
		l.pauses++
		l.nextCheck = time.Now().Add(settleTime)
		return settleTime
	case l.quiet || !any:
		return l.lead(ctx, state, epoch, seen, false)
	}
	return interval
}

// lead makes the room follow what the person has done in their Spotify app. Their
// app is not touched for that. If another song has only begun instead of the
// right one, it counts as long as they have queued it.
func (l *listener) lead(ctx context.Context, state State, epoch int, seen *spotify.Playback, instead bool) time.Duration {
	queue, err := l.player.Queue(ctx)
	if err != nil {
		return l.fail(err)
	}
	if !plays(&spotify.Playback{Track: queue.Current}, Item{Track: seen.Track}) {
		if l.doubts++; l.doubts <= maxDoubts {
			l.nextCheck = time.Now().Add(time.Second)
			return time.Second // they are about to choose yet another song
		}
		queue.Next = nil
	}

	known := l.upcoming
	where, after, queued := known.locate(seen, queue.Next)
	current, any := state.Current()
	beforeCurrent := false
	if l.before.Loaded != nil && l.upcoming.isCurrent(current) && l.heard != current.ID {
		// The app may never have reached the current song of the room.
		if place, a, q := l.before.locate(seen, queue.Next); place != elsewhere {
			known, where, after, queued = l.before, place, a, q
			beforeCurrent = where == fromQueue || where == newQueued
		}
	}
	if shown := len(after.Loaded) - after.Index - 1; where == newQueued && seen.Context != l.context && (shown < enoughSongs || len(known.newIn(queued)) > maxQueuedAtOnce) {
		where = elsewhere // another playlist that leads to one of our songs
	}
	if instead && !beforeCurrent {
		return l.tryAgain(ctx, state, epoch, seen)
	}

	l.log.Info("the person leads in Spotify", "to", where, "position", seen.Position.Round(time.Second), "queued", len(queued), "known", len(known.Queued))

	var front []Item
	switch where {
	case elsewhere:
		waiting := slices.IndexFunc(state.Queue, func(item Item) bool { return plays(seen, item) })
		if known.Loaded != nil || waiting < 0 {
			return l.bring(ctx, state, epoch, seen, queue.Next)
		}
		front = state.Queue[waiting : waiting+1]
		after.load(front)
		after.Hidden = true // nobody knows what comes next
	case sameSong:
		switch {
		case !any:
			return l.bring(ctx, state, epoch, seen, nil)
		case current.ID != known.Current.ID, l.away && l.goesOnWhereTheyLeft(state, seen):
			// They only want to listen again. The room knows where.
			return l.apply(ctx, state, epoch, seen, func(s *State, now time.Time) { s.Play(now) }, nil)
		}
		front = []Item{current}
	case ahead:
		if !any {
			return l.bring(ctx, state, epoch, seen, nil)
		}
		front = itemsWithID(state.Queue, after.Current.ID)
	case fromQueue:
		front = l.queuedItem(state, known, seen.Track)
		if len(front) > 0 {
			after.Current = front[0]
		}
	case newQueued:
		front = newItems(l.person.ID, []spotify.Track{seen.Track}, FromSpotify)
		after.Current = front[0]
	case back:
		front = l.again(&after, known)
		if any && known.Current.ID == known.Loaded[known.Index].ID && known.Current.ID == current.ID {
			front = append(front, current)
		}
	}
	if beforeCurrent {
		if len(front) == 0 {
			return l.tryAgain(ctx, state, epoch, seen) // it was removed in Tutti
		}
		front = append(front, current)
	}

	skipped := l.skippedBy(where, known, after, queued, seen.Track, len(queue.Next) > 0)
	if len(front) == 0 {
		// The song is no longer in the room, but the app does not know that.
		return l.apply(ctx, state, epoch, seen, func(s *State, now time.Time) {
			if current.ID != known.Current.ID {
				s.Play(now)
				return
			}
			s.Take(nil, skipped, 0, now.Add(startDelay))
			s.Playing = len(s.Queue) > 0
		}, &after)
	}
	return l.goAlong(ctx, state, epoch, seen, after, func(s *State, _ time.Time) {
		s.Take(front, skipped, seen.Position, seen.At)
	}, func() {
		if where != elsewhere {
			l.takeQueued(ctx, queued)
		}
	})
}

// bring plays what someone has started in their Spotify app for everyone. The
// songs that come next in the app become theirs in the room.
func (l *listener) bring(ctx context.Context, state State, epoch int, seen *spotify.Playback, next []spotify.Track) time.Duration {
	after := l.upcoming
	if l.before.Loaded != nil && l.heard != after.Current.ID && l.before.startsWithQueued(next) {
		after.Queued = l.before.Queued // the app has not reached the song that was next
	}
	after.Queued, after.Played = without(after.Queued, seen.Track.URI), ""
	for len(next) > 0 && !after.startsWithQueued(next) {
		after.Queued = after.Queued[1:] // played before they started the playlist
	}
	items := newItems(l.person.ID, []spotify.Track{seen.Track}, FromPlaylist)
	list := items
	for _, track := range after.playlistIn(next, seen.Track) {
		item, waiting := l.waiting(state, track)
		if !waiting {
			item = newItems(l.person.ID, []spotify.Track{track}, FromPlaylist)[0]
			items = append(items, item)
		}
		list = append(list[:len(list):len(list)], item)
	}
	after.copy(list)
	return l.goAlong(ctx, state, epoch, seen, after, func(s *State, now time.Time) {
		s.PlayNow(l.person.ID, items, now)
		s.Position, s.Since = seen.Position, seen.At
	}, func() {
		l.log.Info("took over music from Spotify", "songs", len(items), "playlist", seen.Context != "")
		if seen.Context != "" && len(next) > 0 {
			l.rest = &playlistRest{uri: seen.Context, shuffled: seen.Shuffle, after: list[len(list)-1].Track}
		}
	})
}

// waiting finds a song that the room will play anyway. The playlist before the
// new one does not count, because that one ends.
func (l *listener) waiting(state State, track spotify.Track) (Item, bool) {
	for _, item := range state.Queue[min(1, len(state.Queue)):] {
		if replaced := item.FromPlaylist && item.AddedBy == l.person.ID; !replaced && plays(&spotify.Playback{Track: track}, item) {
			return item, true
		}
	}
	return Item{}, false
}

// goAlong changes the room to what the app plays. The app is right already.
func (l *listener) goAlong(ctx context.Context, state State, epoch int, seen *spotify.Playback, after upcoming, change func(*State, time.Time), then func()) time.Duration {
	state, epoch, err := l.room.lead(ctx, state, epoch, change)
	if err != nil {
		return l.notApplied(err)
	}
	now := time.Now()
	if after.Current.ID != l.upcoming.Current.ID {
		l.before, l.previous = l.upcoming, l.upcoming.Current
	}
	l.upcoming, l.epoch, l.rest = after, epoch, nil
	l.resume(seen)
	l.ahead, l.heard, l.heardAt = 0, after.Current.ID, now
	l.ends = now.Add(state.Remaining(now))
	l.nextCheck, l.nextLook = now.Add(2*l.interval()), now.Add(l.interval())
	l.show(StatusInSync, 0)
	then()
	return 0
}

// apply changes the room without the app being right. It gets a command next.
func (l *listener) apply(ctx context.Context, state State, epoch int, seen *spotify.Playback, change func(*State, time.Time), after *upcoming) time.Duration {
	if _, _, err := l.room.lead(ctx, state, epoch, change); err != nil {
		return l.notApplied(err)
	}
	if after != nil {
		l.upcoming = *after
	}
	l.resume(seen)
	l.epoch = -1
	return 0
}

func (l *listener) resume(seen *spotify.Playback) {
	l.away, l.eager, l.following, l.confirmed, l.lagging = false, false, true, true, false
	l.skipped, l.attempts, l.corrections, l.failures, l.doubts = "", 0, 0, 0, 0
	l.restSince, l.lostSince, l.retryAt = time.Time{}, time.Time{}, time.Time{}
	l.seenOn(seen)
	l.context, l.shuffled = seen.Context, seen.Shuffle
}

func (l *listener) notApplied(err error) time.Duration {
	if errors.Is(err, errOutdated) {
		l.nextCheck = time.Time{}
		return 0
	}
	l.log.Error("could not take over what the person does in Spotify", "error", err)
	l.nextCheck = time.Now().Add(settleTime)
	return settleTime
}

// goesOnWhereTheyLeft is true if they have only pressed play. Meanwhile the room
// may have gone on without them.
func (l *listener) goesOnWhereTheyLeft(state State, seen *spotify.Playback) bool {
	moved := seen.Position - l.leftAt
	return moved >= 0 && moved < maxRest && (state.Position-l.leftAt).Abs() > tolerance
}

func itemsWithID(queue []Item, id string) []Item {
	index := slices.IndexFunc(queue, func(item Item) bool { return item.ID == id })
	if id == "" || index < 0 {
		return nil
	}
	return queue[index : index+1 : index+1]
}

// queuedItem finds the song that the room has for one from the queue of the app.
func (l *listener) queuedItem(state State, known upcoming, track spotify.Track) []Item {
	for _, item := range state.Queue {
		if item.FromSpotify && item.AddedBy == l.person.ID && item.Track.URI == track.URI {
			return []Item{item}
		}
	}
	if slices.Contains(known.Missing, track.URI) {
		return newItems(l.person.ID, []spotify.Track{track}, FromSpotify)
	}
	return nil
}

// again returns new items for songs that were over already, up to the current one.
func (l *listener) again(after *upcoming, known upcoming) []Item {
	last := known.Loaded[known.Index]
	fromList := known.Current.ID == last.ID
	after.Loaded = slices.Clone(after.Loaded)
	var items []Item
	for index := after.Index; index < len(after.Loaded); index++ {
		item := after.Loaded[index]
		if fromList && item.ID == last.ID {
			break
		}
		if item.AddedBy == "" { // from before the part of their playlist that we knew
			item.AddedBy, item.FromPlaylist = l.person.ID, true
		}
		isLast := item.ID == last.ID // a song from the queue of the app came after it
		item.ID, item.FromSpotify = rand.Text(), false
		after.Loaded[index] = item
		if items = append(items, item); isLast {
			break
		}
	}
	after.Current = after.Loaded[after.Index]
	return items
}

// skippedBy tells which songs somebody has jumped over in their app. Songs that
// only the room knew are not among them.
func (l *listener) skippedBy(where place, known, after upcoming, queued []spotify.Track, track spotify.Track, answered bool) func(Item) bool {
	var ids []string
	if where == ahead {
		for _, item := range known.Loaded[known.Index+1 : after.Index] {
			ids = append(ids, item.ID)
		}
	}
	var uris []string
	if answered && where != sameSong && where != elsewhere {
		uris = without(known.taken(), track.URI)
		for _, waiting := range queued {
			uris = without(uris, waiting.URI)
		}
	}
	return func(item Item) bool {
		if item.FromSpotify && item.AddedBy == l.person.ID && slices.Contains(uris, item.Track.URI) {
			uris = without(uris, item.Track.URI)
			return true
		}
		return item.ID != "" && slices.Contains(ids, item.ID)
	}
}

// playlistIn returns the songs of a playlist from what comes next in the app. A
// playlist that repeats itself ends where it would begin again.
func (u *upcoming) playlistIn(next []spotify.Track, current spotify.Track) (tracks []spotify.Track) {
	if u.startsWithQueued(next) {
		next = next[len(u.Queued):]
	}
	for _, track := range next {
		known := track.URI == current.URI || slices.ContainsFunc(tracks, func(other spotify.Track) bool { return other.URI == track.URI })
		if track.ID == "" || known {
			break
		}
		tracks = append(tracks, track)
	}
	return tracks
}

// extend adds the songs that have come into sight at the end of someone's own
// playlist. The room may have them already.
func (l *listener) extend(ctx context.Context, state State, next []spotify.Track) {
	shown := len(l.upcoming.Loaded) - l.upcoming.Index - 1
	if len(next) <= shown || len(state.Queue) == 0 {
		return
	}
	var waiting []Item
	for _, item := range state.Queue[1:] {
		if item.FromPlaylist && item.AddedBy == l.person.ID && len(itemsWithID(l.upcoming.Loaded, item.ID)) == 0 {
			waiting = append(waiting, item)
		}
	}
	complete := len(waiting) == 0 && l.rest == nil
	loaded, added := slices.Clone(l.upcoming.Loaded), []Item(nil)
	for _, track := range next[shown:] {
		app := &spotify.Playback{Track: track}
		if track.ID == "" || playsAny(app, loaded) {
			break
		}
		switch {
		case len(waiting) > 0 && plays(app, waiting[0]):
			loaded, waiting = append(loaded, waiting[0]), waiting[1:]
			continue
		case complete:
			item := newItems(l.person.ID, []spotify.Track{track}, FromPlaylist)[0]
			loaded, added = append(loaded, item), append(added, item)
			continue
		}
		break
	}
	if len(added) > 0 {
		if _, err := l.room.addItems(ctx, l.person.ID, added); err != nil {
			l.log.Warn("could not add the next songs of a playlist", "error", err)
			return
		}
	}
	l.upcoming.Loaded = loaded
}

// copyAgain is for someone who has shuffled their playlist in Spotify, or started
// another one with the same song.
func (l *listener) copyAgain(ctx context.Context, next []spotify.Track) {
	current := l.upcoming.Current
	items := newItems(l.person.ID, l.upcoming.playlistIn(next, current.Track), FromPlaylist)
	if err := l.room.replacePlaylist(ctx, l.person.ID, items); err != nil {
		l.log.Warn("could not take over the new order of a playlist", "error", err)
		return
	}
	l.upcoming.copy(append([]Item{current}, items...))
	if l.context != "" && len(items) > 0 {
		l.rest = &playlistRest{uri: l.context, shuffled: l.shuffled, after: items[len(items)-1].Track}
	}
}

// loadRest gets the songs that the queue of the app is too short for.
func (l *listener) loadRest(ctx context.Context, state State) {
	rest := l.rest
	l.rest = nil
	tracks, err := l.player.ContextTracks(ctx, rest.uri, rest.after, rest.shuffled, MaxSongs)
	if err != nil {
		// Spotify does not show every playlist. The queue of the app shows the next
		// songs of it later.
		l.log.Info("could not load the rest of a playlist", "error", err)
		return
	}
	tracks = slices.DeleteFunc(tracks, func(track spotify.Track) bool {
		app := &spotify.Playback{Track: track}
		return playsAny(app, l.upcoming.Loaded) || slices.ContainsFunc(state.Queue, func(item Item) bool {
			return item.AddedBy == l.person.ID && plays(app, item)
		})
	})
	if len(tracks) == 0 {
		return
	}
	if _, err := l.room.Add(ctx, l.person.ID, tracks, FromPlaylist); err != nil && !errors.Is(err, ErrQueueFull) {
		l.log.Warn("could not add the rest of a playlist", "error", err)
	}
}
