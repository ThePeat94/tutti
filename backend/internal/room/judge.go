package room

import (
	"strings"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

const (
	// Small differences stay, because every correction is audible.
	tolerance = 3 * time.Second
	// Right after a command, one more correction does not disturb anyone.
	startTolerance = time.Second
	// Around the change of songs, apps are briefly in the wrong one.
	boundary = 6 * time.Second
	// An unknown song that began together with the one of the room was not
	// chosen by hand. It was waiting in the queue of the app.
	sameStart = 4 * time.Second
)

type verdict int

const (
	inSync         verdict = iota
	wait                   // too early to tell
	seek                   // right song, wrong position
	restart                // send the list of songs again
	pausedByUser           // they stopped the music in their Spotify app
	queuedByUser           // a song from the queue of their app came first
	playsOther             // they play something of their own
	deviceVanished         // their Spotify app is closed
)

// expectation is what the last command should have led to.
type expectation struct {
	item      Item
	position  time.Duration
	remaining time.Duration
	known     func(*spotify.Playback) bool // whether we have loaded or taken over a song
	confirmed bool                         // seen playing since the last command
	tolerance time.Duration
}

// judge compares what a Spotify app does with what it should do. It has no
// side effects, so every rule can be tested without a clock or a network.
func judge(want expectation, seen *spotify.Playback) (verdict, time.Duration) {
	if seen == nil {
		return deviceVanished, 0
	}
	atBoundary := want.position < boundary || want.remaining < boundary
	if !seen.Playing {
		switch {
		case !want.confirmed:
			return restart, 0
		case atBoundary:
			return wait, 0
		}
		return pausedByUser, 0
	}
	drift := seen.Position - want.position
	if plays(seen, want.item) {
		if drift.Abs() > want.tolerance && want.remaining > almostOver {
			return seek, drift
		}
		return inSync, drift
	}

	switch known := want.known(seen); {
	case !known && drift.Abs() < sameStart:
		return queuedByUser, 0
	case atBoundary && want.confirmed:
		return wait, 0
	case known, !want.confirmed:
		return restart, 0
	}
	return playsOther, 0
}

// plays also recognizes the same recording under another ID, because Spotify
// swaps in the version that is licensed in the country of the listener.
func plays(seen *spotify.Playback, item Item) bool {
	if seen.Track.URI == item.Track.URI || seen.LinkedTo == item.Track.URI {
		return true
	}
	sameLength := (seen.Track.Duration - item.Track.Duration).Abs() < 2*time.Second
	return sameLength && sameTitle(seen.Track.Title, item.Track.Title) && seen.Track.Artists == item.Track.Artists
}

// sameTitle ignores additions like " - Remastered" and " (Mono)".
func sameTitle(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	addition, ok := strings.CutPrefix(b, a)
	return ok && a != "" && (addition == "" || strings.HasPrefix(addition, " - ") || strings.HasPrefix(addition, " ("))
}
