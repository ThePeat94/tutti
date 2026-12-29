package room

import (
	"testing"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

func TestJudge(t *testing.T) {
	a, b, c := song("a", 3*time.Minute), song("b", 3*time.Minute), song("c", 4*time.Minute)
	other := song("x", 5*time.Minute)
	middle := expectation{item: a, position: time.Minute, remaining: 2 * time.Minute, loaded: []Item{a, b, c}, confirmed: true, tolerance: tolerance}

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
		{"already in the next song", func(e *expectation) { e.remaining = time.Second }, plays(b, 0), wait},
		{"own music", nil, plays(other, time.Minute), playsOther},
		{"autoplay after the last song", func(e *expectation) { e.item, e.index = c, 2 }, plays(other, 0), restart},
		{"still in the previous song", func(e *expectation) { e.confirmed = false }, plays(other, 0), restart},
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
	want := expectation{item: a, position: time.Minute, remaining: 2 * time.Minute, loaded: []Item{a}, confirmed: true, tolerance: tolerance}

	linked := &spotify.Playback{Playing: true, Position: time.Minute, LinkedTo: a.Track.URI, Track: song("a2", time.Minute).Track}
	if got, _ := judge(want, linked); got != inSync {
		t.Errorf("linked track: %d", got)
	}
	sameSong := a.Track
	sameSong.URI = "spotify:track:other"
	sameSong.Duration += time.Second
	if got, _ := judge(want, &spotify.Playback{Playing: true, Position: time.Minute, Track: sameSong}); got != inSync {
		t.Errorf("same recording: %d", got)
	}
}
