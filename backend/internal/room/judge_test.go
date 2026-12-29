package room

import (
	"testing"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

func TestJudge(t *testing.T) {
	a, b, c := song("a", 3*time.Minute), song("b", 3*time.Minute), song("c", 4*time.Minute)
	other := song("x", 5*time.Minute)
	middle := expectation{
		item: a, previous: c, position: time.Minute, remaining: 2 * time.Minute,
		confirmed: true, heard: true, lastLook: 4 * time.Second, tolerance: tolerance,
	}

	plays := func(item Item, position time.Duration) *spotify.Playback {
		return &spotify.Playback{Playing: true, Track: item.Track, Position: position}
	}
	paused := &spotify.Playback{Track: a.Track, Position: time.Minute}
	after := func(position time.Duration) func(*expectation) {
		return func(e *expectation) { e.position = position }
	}
	left := func(remaining time.Duration) func(*expectation) {
		return func(e *expectation) { e.remaining = remaining }
	}
	begun := func(e *expectation) { e.position, e.heard = 2*time.Second, false }
	told := func(e *expectation) { e.position, e.heard, e.confirmed = 3*time.Second, false, false }

	for _, test := range []struct {
		name   string
		change func(*expectation)
		seen   *spotify.Playback
		want   verdict
	}{
		{"same position", nil, plays(a, time.Minute), inSync},
		{"small drift is left alone", nil, plays(a, time.Minute-2*time.Second), inSync},
		{"loading takes a while", nil, plays(a, time.Minute-4*time.Second), seek},
		{"far off, but the song is almost over", left(time.Second), plays(a, time.Minute-4*time.Second), inSync},
		{"app closed", nil, nil, deviceVanished},

		{"moved ahead in Spotify", nil, plays(a, time.Minute+4*time.Second), movedByUser},
		{"moved back in Spotify", nil, plays(a, 50*time.Second), movedByUser},
		{"far ahead in a song that has just begun", begun, plays(a, 7*time.Second), seek},
		{"far ahead after a command", told, plays(a, 7*time.Second), seek},

		{"paused by the listener", nil, paused, pausedByUser},
		{"command had no effect", func(e *expectation) { e.confirmed = false }, paused, restart},
		{"short gap between two songs", left(2 * time.Second), paused, wait},

		{"skipped in Spotify", nil, plays(b, time.Second), chosenByUser},
		{"something else chosen in Spotify", nil, plays(other, 2*time.Second), chosenByUser},
		{"skipped twice in a row", after(2 * time.Second), plays(b, time.Second), chosenByUser},
		{"back to the previous song", after(2 * time.Second), plays(c, time.Second), chosenByUser},
		{"a podcast", nil, plays(Item{}, time.Minute), playsOther},

		{"already in the next song", left(time.Second), plays(b, 0), wait},
		{"still in the previous song", after(2 * time.Second), plays(c, 4*time.Minute-time.Second), wait},
		{"an old answer", after(2 * time.Second), plays(c, 90*time.Second), wait},
		{"far behind in the previous song", after(10 * time.Second), plays(c, 4*time.Minute-3*time.Second), restart},

		{"another song began instead", begun, plays(other, 2*time.Second), otherStart},
		{"skipped right after the start", begun, plays(b, 0), chosenByUser},
		{"another song began after a command", told, plays(other, time.Second), otherStart},
		{"still in the song before the command", told, plays(other, time.Minute), restart},
	} {
		t.Run(test.name, func(t *testing.T) {
			want := middle
			if test.change != nil {
				test.change(&want)
			}
			if got, _ := judge(want, test.seen); got != test.want {
				t.Errorf("verdict = %d, want %d", got, test.want)
			}
		})
	}
}

func TestJudgeAcceptsTheVersionOfAnotherCountry(t *testing.T) {
	a := song("a", 3*time.Minute)
	want := expectation{item: a, position: time.Minute, remaining: 2 * time.Minute, confirmed: true, tolerance: tolerance}

	linked := &spotify.Playback{Playing: true, Position: time.Minute, LinkedTo: a.Track.URI, Track: song("a2", time.Minute).Track}
	if got, _ := judge(want, linked); got != inSync {
		t.Errorf("linked track: %d", got)
	}
	sameSong := a.Track
	sameSong.URI = "spotify:track:other"
	sameSong.Duration += time.Second
	for _, title := range []string{sameSong.Title, sameSong.Title + " - Remastered 2011"} {
		sameSong.Title = title
		if got, _ := judge(want, &spotify.Playback{Playing: true, Position: time.Minute, Track: sameSong}); got != inSync {
			t.Errorf("%s: %d", title, got)
		}
	}
	sameSong.Title = a.Track.Title + "bsence" // a different song that only begins alike
	if got, _ := judge(want, &spotify.Playback{Playing: true, Position: time.Minute, Track: sameSong}); got == inSync {
		t.Error("two different songs count as the same one")
	}
}
