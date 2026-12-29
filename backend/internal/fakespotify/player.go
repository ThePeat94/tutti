// Package fakespotify imitates Spotify for tests and for trying Tutti without
// a Spotify account.
package fakespotify

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// Player behaves like the Spotify app of one person, including the parts that
// make synchronizing hard: commands take effect late, songs that the person has
// queued come before the loaded list and survive a new one, and after the last
// song it continues with music of its own choice.
type Player struct {
	Latency time.Duration
	Lookup  func(uri string) spotify.Track
	Refuses []string // commands that this app does not support

	mu       sync.Mutex
	device   *spotify.Device
	active   bool
	list     []spotify.Track
	index    int
	context  string // the playlist that the list is from, if the person has started it
	queued   []spotify.Track
	between  *spotify.Track // a queued song that plays before the list goes on
	playing  bool
	position time.Duration
	since    time.Time
	shuffle  bool
	repeat   bool
	missing  []string // IDs of songs that are not available in the country
	failure  error
	commands []string
	requests int
}

var Autoplay = spotify.Track{ID: "autoplay", URI: "spotify:track:autoplay", Title: "Chosen by Spotify", Artists: "Somebody", Duration: 3 * time.Minute}

func (p *Player) Playback(context.Context) (*spotify.Playback, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests++
	if p.failure != nil {
		return nil, p.failure
	}
	if p.device == nil || !p.active {
		return nil, nil
	}
	now := time.Now()
	p.roll(now)
	seen := &spotify.Playback{At: now, Device: *p.device, Playing: p.playing, Position: p.positionAt(now), Shuffle: p.shuffle, Repeat: p.repeat, Context: p.context}
	if len(p.list) > 0 {
		seen.Track = p.current()
	}
	return seen, nil
}

func (p *Player) Queue(context.Context) (*spotify.Queue, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests++
	if p.failure != nil {
		return nil, p.failure
	}
	if len(p.list) == 0 {
		return &spotify.Queue{Next: slices.Clone(p.queued)}, nil
	}
	p.roll(time.Now())
	queue := append(slices.Clone(p.queued), p.list[p.index+1:]...)
	queue = append(queue, Autoplay)
	return &spotify.Queue{Current: p.current(), Next: queue[:min(len(queue), spotify.QueueLimit)]}, nil
}

func (p *Player) current() spotify.Track {
	if p.between != nil {
		return *p.between
	}
	return p.list[p.index]
}

func (p *Player) advance() {
	if p.between = nil; len(p.queued) > 0 {
		p.between, p.queued = &p.queued[0], p.queued[1:]
		return
	}
	p.index++
	p.skipMissing()
}

// ContextTracks returns the songs after one of them in the playlist that plays.
func (p *Player) ContextTracks(_ context.Context, uri string, after spotify.Track, _ bool, limit int) ([]spotify.Track, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests++
	index := slices.IndexFunc(p.list, func(track spotify.Track) bool { return track.URI == after.URI })
	if p.failure != nil || uri == "" || uri != p.context || index < 0 {
		return nil, p.failure
	}
	rest := p.list[index+1:]
	return slices.Clone(rest[:min(len(rest), limit)]), nil
}

func (p *Player) Devices(context.Context) ([]spotify.Device, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests++
	if p.device == nil {
		return nil, p.failure
	}
	return []spotify.Device{*p.device}, p.failure
}

func (p *Player) Play(_ context.Context, uris []string, position time.Duration, deviceID string) error {
	return p.command("play", deviceID, func(now time.Time) {
		p.list, p.context = nil, ""
		for _, uri := range uris {
			p.list = append(p.list, p.Lookup(uri))
		}
		p.between = nil
		p.index, p.playing, p.position, p.since = 0, true, position, now.Add(p.Latency)
		if p.skipMissing() {
			p.position = 0
		}
	})
}

// skipMissing goes on to the next song of the list that is available.
func (p *Player) skipMissing() (skipped bool) {
	for p.index < len(p.list) && slices.Contains(p.missing, p.list[p.index].ID) {
		p.index++
		skipped = true
	}
	if p.index >= len(p.list) {
		p.list, p.index = append(p.list, Autoplay), len(p.list)
	}
	return skipped
}

func (p *Player) Resume(context.Context) error {
	return p.command("resume", "", func(now time.Time) {
		p.playing, p.since = len(p.list) > 0, now.Add(p.Latency)
	})
}

func (p *Player) Next(context.Context) error {
	return p.command("next", "", func(now time.Time) {
		p.advance()
		p.playing, p.position, p.since = true, 0, now.Add(p.Latency)
	})
}

func (p *Player) Pause(context.Context) error {
	return p.command("pause", "", p.pause)
}

func (p *Player) Seek(_ context.Context, position time.Duration) error {
	return p.command("seek", "", func(now time.Time) {
		p.position, p.since = position, now.Add(p.Latency)
	})
}

func (p *Player) PlayInOrder(context.Context) error {
	return p.command("order", "", func(time.Time) { p.shuffle, p.repeat = false, false })
}

func (p *Player) StopRepeating(context.Context) error {
	return p.command("no repeat", "", func(time.Time) { p.repeat = false })
}

func (p *Player) command(name, deviceID string, apply func(time.Time)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests++
	if p.failure != nil {
		return p.failure
	}
	if p.device == nil || (!p.active && deviceID != p.device.ID) {
		return spotify.ErrNoDevice
	}
	if slices.Contains(p.Refuses, name) {
		return &spotify.APIError{Status: http.StatusForbidden, Message: "Player command failed: Restriction violated"}
	}
	p.active = true
	p.commands = append(p.commands, name)
	now := time.Now()
	p.roll(now)
	apply(now)
	return nil
}

func (p *Player) positionAt(now time.Time) time.Duration {
	if !p.playing {
		return p.position
	}
	return p.position + max(0, now.Sub(p.since))
}

// roll moves on to the song that plays now.
func (p *Player) roll(now time.Time) {
	for p.playing && p.positionAt(now) >= p.current().Duration {
		p.since = p.since.Add(p.current().Duration - p.position)
		p.position = 0
		p.advance()
	}
}

func (p *Player) pause(now time.Time) {
	p.position = p.positionAt(now)
	p.playing = false
}

func (p *Player) change(apply func(now time.Time)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	p.roll(now)
	apply(now)
}

// The methods below are what the person does in their Spotify app.

func (p *Player) Open(device spotify.Device, active bool) {
	p.change(func(time.Time) { p.device, p.active = &device, active })
}

func (p *Player) Close() {
	p.change(func(now time.Time) {
		p.pause(now)
		p.device, p.active = nil, false
	})
}

// Reset closes the app and forgets everything it was playing.
func (p *Player) Reset() {
	p.change(func(time.Time) {
		p.device, p.active, p.playing, p.shuffle, p.repeat = nil, false, false, false, false
		p.list, p.index, p.context, p.queued, p.between, p.position = nil, 0, "", nil, nil, 0
	})
}

func (p *Player) PressPause() { p.change(p.pause) }

func (p *Player) PressPlay() {
	p.change(func(now time.Time) { p.playing, p.since = len(p.list) > 0, now })
}

// PressNext skips to the next song.
func (p *Player) PressNext() {
	p.change(func(now time.Time) {
		p.advance()
		p.playing, p.position, p.since = true, 0, now
	})
}

// PressPrevious begins the song again, or the one before it if it has just begun.
func (p *Player) PressPrevious() {
	p.change(func(now time.Time) {
		if p.positionAt(now) < 3*time.Second {
			if p.between == nil && p.index > 0 {
				p.index--
			}
			p.between = nil
		}
		p.playing, p.position, p.since = len(p.list) > 0, 0, now
	})
}

// AddToQueue is what "Add to queue" in the menu of a song does. Spotify does not
// offer it for songs that are missing in the country.
func (p *Player) AddToQueue(track spotify.Track) {
	p.change(func(time.Time) {
		if !slices.Contains(p.missing, track.ID) {
			p.queued = append(p.queued, track)
		}
	})
}

// Choose plays a single song, like one from the search.
func (p *Player) Choose(track spotify.Track) { p.Start("", []spotify.Track{track}, 0) }

// Start plays a playlist or an album from one of its songs on.
func (p *Player) Start(uri string, tracks []spotify.Track, index int) {
	p.change(func(now time.Time) {
		p.between, p.context = nil, uri
		p.list, p.index, p.playing, p.position, p.since = slices.Clone(tracks), index, true, 0, now
		p.skipMissing()
	})
}

// Drag moves the position to where the person lets go of it.
func (p *Player) Drag(position time.Duration) {
	p.change(func(now time.Time) { p.position, p.since = position, now })
}

// Reorder changes what comes after the current song, like shuffle does.
func (p *Player) Reorder(tracks []spotify.Track) {
	p.change(func(time.Time) { p.list = slices.Clone(tracks) })
}

// Stall stops the sound for a while, like a bad connection does.
func (p *Player) Stall(d time.Duration) {
	p.change(func(now time.Time) { p.position, p.since = p.positionAt(now), now.Add(d) })
}

// Jump moves the position a little.
func (p *Player) Jump(by time.Duration) {
	p.change(func(time.Time) { p.position += by })
}

func (p *Player) TurnOnShuffle() { p.change(func(time.Time) { p.shuffle = true }) }
func (p *Player) TurnOnRepeat()  { p.change(func(time.Time) { p.repeat = true }) }

// Miss moves the person to a country without the songs with these IDs.
func (p *Player) Miss(ids ...string) { p.change(func(time.Time) { p.missing = ids }) }

// Fail makes every request end with err, until it is called with nil.
func (p *Player) Fail(err error) { p.change(func(time.Time) { p.failure = err }) }

// Requests counts the requests since the last call.
func (p *Player) Requests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	requests := p.requests
	p.requests = 0
	return requests
}

// Commands lists what the player was told to do since the last call.
func (p *Player) Commands() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	commands := slices.Clone(p.commands)
	p.commands = nil
	return commands
}
