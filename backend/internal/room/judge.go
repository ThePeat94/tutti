package room

import (
	"slices"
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
)

type verdict int

const (
	inSync         verdict = iota
	wait                   // too early to tell
	seek                   // right song, wrong position
	restart                // send the list of songs again
	pausedByUser           // they stopped the music in their Spotify app
	playsOther             // they play something of their own
	deviceVanished         // their Spotify app is closed
)

// expectation is what the last command should have led to.
type expectation struct {
	item      Item
	position  time.Duration
	remaining time.Duration
	loaded    []Item // the songs their app knows about
	index     int    // of item in loaded
	confirmed bool   // seen playing since the last command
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
	if plays(seen, want.item) {
		drift := seen.Position - want.position
		if drift.Abs() > want.tolerance {
			return seek, drift
		}
		return inSync, drift
	}

	switch known := slices.ContainsFunc(want.loaded, func(item Item) bool { return plays(seen, item) }); {
	case atBoundary && want.confirmed:
		return wait, 0
	case known, !want.confirmed, want.index == len(want.loaded)-1:
		// At the end of its list, Spotify continues with songs of its own choice.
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
	return sameLength && seen.Track.Title == item.Track.Title && seen.Track.Artists == item.Track.Artists
}
