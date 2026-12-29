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
	// A song that began together with the one of the room was not chosen by hand.
	// It was waiting in the queue of the app, or the right one is missing there.
	// After a command it is less certain when a song has begun.
	sameStart        = 1500 * time.Millisecond
	sameStartCommand = 4 * time.Second
	// An answer of Spotify may be old, but not by more than this.
	answerAge = 3 * time.Second
)

type verdict int

const (
	inSync         verdict = iota
	wait                   // too early to tell
	seek                   // right song, but the app has fallen behind
	restart                // send the list of songs again
	movedByUser            // they went to another position in their Spotify app
	chosenByUser           // they went to another song in their Spotify app
	otherStart             // another song began instead of the right one
	pausedByUser           // they stopped the music in their Spotify app
	playsOther             // a podcast or something else that is not a song
	deviceVanished         // their Spotify app is closed
)

// expectation is what the last command should have led to.
type expectation struct {
	item      Item
	previous  Item // the song before it
	position  time.Duration
	remaining time.Duration
	confirmed bool          // the app has followed since the last command
	heard     bool          // and it has already been seen in this song
	ahead     time.Duration // the difference to the room at the last look
	lastLook  time.Duration // how long ago that was
	tolerance time.Duration
}

// judge compares what a Spotify app does with what it should do. It has no
// side effects, so every rule can be tested without a clock or a network.
//
// An app that has followed the room can only leave it if the person does
// something. Everything else needs an explanation here, because the whole room
// goes where that person goes.
func judge(want expectation, seen *spotify.Playback) (verdict, time.Duration) {
	if seen == nil {
		return deviceVanished, 0
	}
	if !seen.Playing {
		switch {
		case !want.confirmed:
			return restart, 0
		case want.position < boundary, want.remaining < boundary:
			return wait, 0
		}
		return pausedByUser, 0
	}

	drift := seen.Position - want.position
	if plays(seen, want.item) {
		switch change := drift - want.ahead; {
		// An app that is loading stands still, but it never goes back or ahead.
		case want.confirmed && want.heard && (change > tolerance || change < -want.lastLook-time.Second):
			return movedByUser, drift
		case drift.Abs() > want.tolerance && want.remaining > almostOver:
			return seek, drift
		}
		return inSync, drift
	}

	left := seen.Track.Duration - seen.Position
	switch {
	case !want.confirmed && drift.Abs() < sameStartCommand:
		return otherStart, drift
	case !want.confirmed:
		return restart, 0
	case want.remaining < boundary:
		return wait, 0 // the app is ahead and in the next song already
	case plays(seen, want.previous) && (left < boundary || seen.Position > want.lastLook+answerAge):
		if want.position < boundary {
			return wait, 0
		}
		return restart, 0
	case seen.Track.ID == "":
		return playsOther, 0
	case !want.heard && (drift-want.ahead).Abs() < sameStart:
		return otherStart, drift
	}
	return chosenByUser, drift
}

// plays also recognizes the same recording under another ID, because Spotify
// swaps in the version that is licensed in the country of the listener.
func plays(seen *spotify.Playback, item Item) bool {
	if item.Track.URI == "" {
		return false
	}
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
