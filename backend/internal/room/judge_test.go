package room

import (
	"testing"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

func listed(items ...Item) func(*spotify.Playback) bool {
	return func(seen *spotify.Playback) bool { return playsAny(seen, items) }
}

func TestJudge(t *testing.T) {
	a, b, c := song("a", 3*time.Minute), song("b", 3*time.Minute), song("c", 4*time.Minute)
	other := song("x", 5*time.Minute)
	middle := expectation{item: a, position: time.Minute, remaining: 2 * time.Minute, known: listed(a, b, c), confirmed: true, tolerance: tolerance}

	plays := func(item Item, position time.Duration) *spotify.Playback {
		return &spotify.Playback{Playing: true, Track: item.Track, Position: position}
	}
	paused := &spotify.Playback{Track: a.Track, Position: time.Minute}

	for _, test := range []struct {
		name   string
		change func(*expectation)
		seen   *spotify.Playback
		want   verdict
	}{
		{"same position", nil, plays(a, time.Minute), inSync},
		{"small drift is left alone", nil, plays(a, time.Minute-2*time.Second), inSync},
		{"large drift", nil, plays(a, time.Minute+4*time.Second), seek},
		{"app closed", nil, nil, deviceVanished},
		{"paused by the listener", nil, paused, pausedByUser},
		{"command had no effect", func(e *expectation) { e.confirmed = false }, paused, restart},
		{"short gap between two songs", func(e *expectation) { e.remaining = 2 * time.Second }, paused, wait},
		{"skipped in Spotify", nil, plays(b, time.Second), restart},
		{"far off, but the song is almost over", func(e *expectation) { e.remaining = time.Second }, plays(a, -5*time.Second), inSync},
		{"already in the next song", func(e *expectation) { e.remaining = time.Second }, plays(b, 0), wait},
		{"own music", nil, plays(other, 10*time.Second), playsOther},
		{"queued in Spotify and next", func(e *expectation) { e.position = 3 * time.Second }, plays(other, 2*time.Second), queuedByUser},
		{"still in their own music", func(e *expectation) { e.confirmed, e.position = false, 3*time.Second }, plays(other, time.Minute), restart},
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
	want := expectation{item: a, position: time.Minute, remaining: 2 * time.Minute, known: listed(a), confirmed: true, tolerance: tolerance}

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
