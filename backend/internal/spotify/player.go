package spotify

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// Playback is what a Spotify app was doing at the time At.
type Playback struct {
	At       time.Time
	Device   Device
	Playing  bool
	Track    Track
	LinkedTo string // the requested track, if Spotify plays another version of it
	Position time.Duration
	Shuffle  bool
	Repeat   bool
	Context  string // the playlist or album the song comes from, empty for our own lists
}

type deviceBody struct {
	Device
	Restricted bool `json:"is_restricted"`
}

// Playback returns nil if no Spotify app is active.
func (s *Session) Playback(ctx context.Context) (*Playback, error) {
	var body struct {
		Device     *deviceBody `json:"device"`
		Playing    bool        `json:"is_playing"`
		ProgressMs int64       `json:"progress_ms"`
		Item       *trackBody  `json:"item"`
		Shuffle    bool        `json:"shuffle_state"`
		Repeat     string      `json:"repeat_state"`
		Context    *struct {
			URI string `json:"uri"`
		} `json:"context"`
	}
	sent := time.Now()
	if err := s.call(ctx, http.MethodGet, "/me/player", nil, nil, &body); err != nil {
		return nil, err
	}
	if body.Device == nil {
		return nil, nil
	}
	playback := &Playback{
		// The answer describes a moment between request and response.
		At:       sent.Add(time.Since(sent) / 2),
		Device:   body.Device.Device,
		Playing:  body.Playing,
		Position: time.Duration(body.ProgressMs) * time.Millisecond,
		Shuffle:  body.Shuffle,
		Repeat:   body.Repeat != "" && body.Repeat != "off",
	}
	if body.Context != nil {
		playback.Context = body.Context.URI
	}
	if body.Item != nil {
		if playback.Track = body.Item.track(); !body.Item.playable() {
			playback.Track.ID = "" // a podcast or a local file
		}
		if body.Item.LinkedFrom != nil {
			playback.LinkedTo = body.Item.LinkedFrom.URI
		}
	}
	return playback, nil
}

// QueueLimit is the number of songs that Spotify shows from a longer queue.
const QueueLimit = 20

// Queue is what an app plays after the current song: first the songs that the
// person has queued themselves, then the rest of the loaded list.
type Queue struct {
	Current Track
	Next    []Track
}

func (s *Session) Queue(ctx context.Context) (*Queue, error) {
	var body struct {
		Current *trackBody  `json:"currently_playing"`
		Queue   []trackBody `json:"queue"`
	}
	if err := s.call(ctx, http.MethodGet, "/me/player/queue", nil, nil, &body); err != nil {
		return nil, err
	}
	queue := &Queue{Next: make([]Track, len(body.Queue))}
	if body.Current != nil {
		queue.Current = body.Current.track()
	}
	for i, item := range body.Queue {
		if queue.Next[i] = item.track(); !item.playable() {
			queue.Next[i].ID = "" // a podcast or a local file
		}
	}
	return queue, nil
}

// Devices lists the open Spotify apps that can be controlled.
func (s *Session) Devices(ctx context.Context) ([]Device, error) {
	var body struct {
		Devices []deviceBody `json:"devices"`
	}
	if err := s.call(ctx, http.MethodGet, "/me/player/devices", nil, nil, &body); err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(body.Devices))
	for _, device := range body.Devices {
		if device.ID != "" && !device.Restricted {
			devices = append(devices, device.Device)
		}
	}
	return devices, nil
}

// Play starts the first of the given tracks at position. The others follow
// without another request. An empty deviceID means the active device.
func (s *Session) Play(ctx context.Context, uris []string, position time.Duration, deviceID string) error {
	query := url.Values{}
	if deviceID != "" {
		query.Set("device_id", deviceID)
	}
	return s.call(ctx, http.MethodPut, "/me/player/play", query, map[string]any{
		"uris":        uris,
		"position_ms": position.Milliseconds(),
	}, nil)
}

// Resume continues with the song and the list that are loaded already.
func (s *Session) Resume(ctx context.Context) error {
	return unlessDone(s.call(ctx, http.MethodPut, "/me/player/play", nil, nil, nil))
}

func (s *Session) Pause(ctx context.Context) error {
	return unlessDone(s.call(ctx, http.MethodPut, "/me/player/pause", nil, nil, nil))
}

// unlessDone ignores that Spotify refuses to pause or resume twice.
func unlessDone(err error) error {
	var apiError *APIError
	if errors.As(err, &apiError) && apiError.Status == http.StatusForbidden && !errors.Is(err, ErrPremiumRequired) && !errors.Is(err, ErrNotAllowed) {
		return nil
	}
	return err
}

// Next plays the next song of the loaded list.
func (s *Session) Next(ctx context.Context) error {
	return s.call(ctx, http.MethodPost, "/me/player/next", nil, nil, nil)
}

func (s *Session) Seek(ctx context.Context, position time.Duration) error {
	query := url.Values{"position_ms": {strconv.FormatInt(position.Milliseconds(), 10)}}
	return s.call(ctx, http.MethodPut, "/me/player/seek", query, nil, nil)
}

// PlayInOrder turns shuffle and repeat off, because both change what comes next.
func (s *Session) PlayInOrder(ctx context.Context) error {
	return errors.Join(
		s.call(ctx, http.MethodPut, "/me/player/shuffle", url.Values{"state": {"false"}}, nil, nil),
		s.StopRepeating(ctx),
	)
}

func (s *Session) StopRepeating(ctx context.Context) error {
	return s.call(ctx, http.MethodPut, "/me/player/repeat", url.Values{"state": {"off"}}, nil, nil)
}
