package room

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/fakespotify"
	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// TestRandomEvenings lets five people do what they want for hours. Whatever
// happens, Ada must hear the song of the room, because she never touches the
// player in her Spotify app. The room must not change unless somebody does
// something. In the end everyone gets back together.
func TestRandomEvenings(t *testing.T) {
	for seed := range uint64(60) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			inBubble(t, []string{"ada", "ben", "cleo", "dan", "eve"}, func(p *party) { randomEvening(p, seed) })
		})
	}
}

func randomEvening(p *party, seed uint64) {
	random := rand.New(rand.NewPCG(seed, 0))
	names := []string{"ada", "ben", "cleo", "dan", "eve"}
	var songs []spotify.Track // written before the apps start and only read then
	for i := range 1600 {
		songs = append(songs, song(fmt.Sprint(i), time.Duration(20+random.IntN(200))*time.Second).Track)
	}
	used := 0
	newSong := func() spotify.Track {
		used++
		return songs[used-1]
	}
	newSongs := func(count int) (tracks []spotify.Track) {
		for range count {
			tracks = append(tracks, newSong())
		}
		return tracks
	}
	add := func(name string) { _, _ = p.room.Add(p.ctx, name, newSongs(1+random.IntN(4)), Picked) }
	for _, name := range names {
		p.players[name].Latency = time.Duration(100+random.IntN(900)) * time.Millisecond
		p.players[name].Lookup = func(uri string) spotify.Track {
			if uri == fakespotify.Autoplay.URI {
				return fakespotify.Autoplay
			}
			return songs[slices.IndexFunc(songs, func(track spotify.Track) bool { return track.URI == uri })]
		}
		add(name)
	}
	var missing []string
	for i := 0; i < len(songs); i += 8 {
		missing = append(missing, songs[i].ID)
	}
	p.players["ben"].Miss(missing...)
	p.play()

	var history []string
	pressed := map[string]string{} // who has queued which song in Spotify
	takenOver := map[string]bool{}
	stalled := map[string]bool{}
	wrong := 0
	var before Snapshot
	var acted time.Time
	watch := func(d time.Duration) {
		for range int(d / time.Second) {
			p.after(time.Second)
			snapshot := p.room.Snapshot()
			if reason := changedAlone(before, snapshot); reason != "" && time.Since(acted) > quietAfter {
				p.Fatalf("%s although nobody has done anything for %s, after %v", reason, time.Since(acted), history)
			}
			before = snapshot
			for _, item := range snapshot.Queue {
				if !item.FromSpotify || takenOver[item.ID] || item.Track.URI == fakespotify.Autoplay.URI {
					continue
				}
				if pressed[item.Track.URI] != item.AddedBy {
					p.Fatalf("%s did not queue %s in Spotify, or only once, after %v", item.AddedBy, item.Track.ID, history)
				}
				takenOver[item.ID] = true
				delete(pressed, item.Track.URI)
			}
			seen, _ := p.players["ada"].Playback(p.ctx)
			if wrong++; !snapshot.Playing || (seen.Playing && seen.Track.URI == snapshot.Queue[0].Track.URI) {
				wrong = 0
			}
			if wrong > 4 {
				p.Fatalf("ada hears %s (playing: %v) instead of %s for %d s after %v", seen.Track.ID, seen.Playing, snapshot.Queue[0].Track.ID, wrong, history)
			}
		}
	}

	for step := range 80 {
		if step == 40 {
			p.restart(5 * time.Second)
			p.after(time.Second)
		}
		name := names[random.IntN(len(names))]
		app := p.players[name]
		queue := p.room.Snapshot().Queue
		var some Item
		if len(queue) > 0 {
			some = queue[random.IntN(len(queue))]
		}
		action := random.IntN(23)
		acted = time.Now()
		history = append(history, fmt.Sprintf("%s:%d", name, action))
		switch action {
		case 0, 1:
			add(name)
		case 2, 3:
			track := newSong()
			pressed[track.URI] = name
			app.AddToQueue(track)
		case 4:
			if len(queue) > 0 {
				_ = p.room.Skip(p.ctx, queue[0].ID)
			}
		case 5:
			if len(queue) > 0 {
				_ = p.room.Seek(p.ctx, queue[0].ID, time.Duration(random.Int64N(int64(queue[0].Track.Duration))))
			}
		case 6:
			p.must(p.room.Pause(p.ctx))
		case 7:
			p.must(p.room.Play(p.ctx, name))
		case 8:
			_ = p.room.Remove(p.ctx, some.AddedBy, some.ID)
		case 9:
			_ = p.room.Move(p.ctx, some.AddedBy, some.ID, random.IntN(5))
		case 10:
			p.must(p.room.Shuffle(p.ctx, name))
		}
		switch action {
		case 16:
			_, _ = p.room.PlayNow(p.ctx, name, newSongs(1), Picked)
		case 17:
			_, _ = p.room.PlayNow(p.ctx, name, newSongs(1+random.IntN(6)), FromPlaylist)
		case 18:
			_ = p.room.Jump(p.ctx, name, some.ID)
		}
		if name != "ada" {
			switch action {
			case 11:
				app.PressPause()
			case 12:
				app.PressPlay()
			case 13:
				app.PressNext()
			case 14:
				app.Close()
				app.Open(phone, random.IntN(2) == 0)
			case 15:
				p.room.Rejoin(name, "")
			case 19:
				app.PressPrevious()
			case 20:
				if seen, _ := app.Playback(p.ctx); seen != nil {
					app.Drag(time.Duration(random.Int64N(int64(max(seen.Track.Duration, 1)))))
				}
			case 21:
				uri := fmt.Sprint("spotify:playlist:", step)
				app.Start(uri, newSongs(3+random.IntN(10)), random.IntN(3))
			case 22:
				stalled[name] = true
				app.Stall(time.Duration(random.IntN(15)) * time.Second)
			}
		}
		watch(time.Duration(random.IntN(45)) * time.Second)
	}

	p.players["ben"].Miss()
	for _, name := range names {
		add(name)
		p.players[name].Open(phone, true)
	}
	for _, name := range names {
		p.room.Rejoin(name, "")
	}
	p.play()
	for range 4 { // one of these moments is not around a change of songs
		p.after(25 * time.Second)
		if together(p, names, stalled) {
			return
		}
	}
	for _, name := range names {
		seen, _ := p.players[name].Playback(p.ctx)
		p.Errorf("%s is %s and hears %s at %s", name, p.status(name), seen.Track.ID, seen.Position)
	}
	p.Errorf("the room plays %s at %s after %v", p.order(), p.room.Snapshot().Position, history)
}

// quietAfter is how long the effect of an action may take, also on an app that
// has been away.
const quietAfter = 25 * time.Second

func changedAlone(before, after Snapshot) string {
	if before.At.IsZero() || !before.Playing || len(before.Queue) == 0 {
		return ""
	}
	left := before.Queue[0].Track.Duration - before.Position
	passed := after.At.Sub(before.At)
	switch {
	case left < passed+time.Second:
		return "" // the song was over
	case len(after.Queue) == 0 || after.Queue[0].ID != before.Queue[0].ID:
		return "the song has changed"
	case !after.Playing:
		return "the music has stopped"
	case (after.Position - before.Position - passed).Abs() > time.Second:
		return "the position has changed"
	}
	return ""
}

// together allows more for the ones who have lost a moment, because the room does
// not correct what nobody hears.
func together(p *party, names []string, stalled map[string]bool) bool {
	snapshot := p.room.Snapshot()
	for _, name := range names {
		allowed := 1500 * time.Millisecond
		if stalled[name] {
			allowed = tolerance
		}
		seen, _ := p.players[name].Playback(p.ctx)
		if seen == nil || !seen.Playing || seen.Track.URI != snapshot.Queue[0].Track.URI || (seen.Position-snapshot.Position).Abs() > allowed {
			return false
		}
	}
	return true
}
