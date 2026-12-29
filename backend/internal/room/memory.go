package room

import (
	"context"
	"encoding/json"
	"slices"
	"time"
)

// memory is what a worker has to know after a restart of the server. The apps
// play on meanwhile, and looking at them does not tell why.
type memory struct {
	Following bool     `json:"following,omitempty"`
	Away      Status   `json:"away,omitempty"`
	Skipped   string   `json:"skipped,omitempty"`
	Upcoming  upcoming `json:"upcoming"`
}

func (m memory) equals(other memory) bool {
	a, b := m.Upcoming, other.Upcoming
	return m.Following == other.Following && m.Away == other.Away && m.Skipped == other.Skipped &&
		a.Current == b.Current && a.Index == b.Index && a.Played == b.Played && a.Hidden == b.Hidden && a.Own == b.Own &&
		slices.Equal(a.Loaded, b.Loaded) && slices.Equal(a.Queued, b.Queued) && slices.Equal(a.Missing, b.Missing)
}

// remember saves the memory if it has changed.
func (l *listener) remember() {
	known := memory{Following: l.following, Skipped: l.skipped, Upcoming: l.upcoming}
	if l.away {
		known.Away = l.room.statusOf(l)
	}
	if known.equals(l.saved) || time.Now().Before(l.saveAgain) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	encoded, err := json.Marshal(known)
	if err == nil {
		err = l.room.store.SaveListener(ctx, l.person.ID, encoded)
	}
	if err != nil {
		l.log.Error("could not save what is known about the Spotify app", "error", err)
		l.saveAgain = time.Now().Add(maxBackoff)
		return
	}
	l.saved = known
}

// restore goes on where the worker was before the restart. The queue of the app
// also matters to someone who has just joined, because it survives everything.
func (l *listener) restore(saved []byte, joining bool, state State, epoch int) {
	var known memory
	if err := json.Unmarshal(saved, &known); err != nil {
		l.log.Error("could not read what is known about the Spotify app", "error", err)
		return
	}
	l.saved, l.upcoming = known, known.Upcoming
	if joining {
		l.upcoming.forget()
		return
	}
	l.following, l.skipped = known.Following, known.Skipped
	switch {
	case known.Away != "":
		l.away, l.status, l.quiet = true, known.Away, known.Away == StatusPaused
	case l.skipped != "":
		l.status = StatusUnplayable
	case l.following:
		l.confirmed, l.epoch, l.status = true, epoch, StatusSyncing
		l.previous = l.upcoming.Current
		if current, ok := state.Current(); ok {
			l.upcoming.catchUp(current)
		}
	}
}
