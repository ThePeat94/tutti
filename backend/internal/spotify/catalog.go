package spotify

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	searchLimit   = 10 // the maximum for apps in the Personal tier
	playlistLimit = 50
)

type Track struct {
	ID       string        `json:"id"`
	URI      string        `json:"uri"`
	Title    string        `json:"title"`
	Artists  string        `json:"artists"`
	ImageURL string        `json:"imageUrl"`
	Duration time.Duration `json:"duration"`
}

type Profile struct {
	ID       string
	Name     string
	ImageURL string
}

type Playlist struct {
	ID       string
	Name     string
	ImageURL string
	Tracks   int
}

type image struct {
	URL   string `json:"url"`
	Width int    `json:"width"`
}

type trackBody struct {
	ID         string `json:"id"`
	URI        string `json:"uri"`
	Type       string `json:"type"`
	Name       string `json:"name"`
	DurationMs int64  `json:"duration_ms"`
	IsLocal    bool   `json:"is_local"`
	Artists    []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Images []image `json:"images"`
	} `json:"album"`
	LinkedFrom *struct {
		URI string `json:"uri"`
	} `json:"linked_from"`
}

func (t trackBody) track() Track {
	artists := make([]string, len(t.Artists))
	for i, artist := range t.Artists {
		artists[i] = artist.Name
	}
	return Track{
		ID:       t.ID,
		URI:      t.URI,
		Title:    t.Name,
		Artists:  strings.Join(artists, ", "),
		ImageURL: coverURL(t.Album.Images),
		Duration: time.Duration(t.DurationMs) * time.Millisecond,
	}
}

func (t trackBody) playable() bool {
	return t.ID != "" && !t.IsLocal && t.DurationMs > 0 && (t.Type == "" || t.Type == "track")
}

// coverURL picks the medium size: sharp on a phone, without loading 640 px for a list.
func coverURL(images []image) string {
	for _, candidate := range images {
		if candidate.Width > 0 && candidate.Width <= 300 {
			return candidate.URL
		}
	}
	if len(images) > 0 {
		return images[0].URL
	}
	return ""
}

func (s *Session) Me(ctx context.Context) (Profile, error) {
	var body struct {
		ID          string  `json:"id"`
		DisplayName string  `json:"display_name"`
		Images      []image `json:"images"`
	}
	if err := s.call(ctx, http.MethodGet, "/me", nil, nil, &body); err != nil {
		return Profile{}, err
	}
	name := body.DisplayName
	if name == "" {
		name = body.ID
	}
	return Profile{ID: body.ID, Name: name, ImageURL: coverURL(body.Images)}, nil
}

func (s *Session) Search(ctx context.Context, text string) ([]Track, error) {
	var body struct {
		Tracks struct {
			Items []trackBody `json:"items"`
		} `json:"tracks"`
	}
	query := url.Values{"q": {text}, "type": {"track"}, "limit": {strconv.Itoa(searchLimit)}}
	if err := s.call(ctx, http.MethodGet, "/search", query, nil, &body); err != nil {
		return nil, err
	}
	tracks := make([]Track, 0, len(body.Tracks.Items))
	for _, item := range body.Tracks.Items {
		if item.playable() {
			tracks = append(tracks, item.track())
		}
	}
	return tracks, nil
}

func (s *Session) Track(ctx context.Context, id string) (Track, error) {
	var body trackBody
	err := s.call(ctx, http.MethodGet, "/tracks/"+url.PathEscape(id), nil, nil, &body)
	return body.track(), err
}

func (s *Session) Playlists(ctx context.Context) ([]Playlist, error) {
	type count struct {
		Total int `json:"total"`
	}
	var body struct {
		Items []*struct {
			ID     string  `json:"id"`
			Name   string  `json:"name"`
			Images []image `json:"images"`
			Items  count   `json:"items"`
			Tracks count   `json:"tracks"` // the name before February 2026
		} `json:"items"`
	}
	query := url.Values{"limit": {strconv.Itoa(playlistLimit)}}
	if err := s.call(ctx, http.MethodGet, "/me/playlists", query, nil, &body); err != nil {
		return nil, err
	}
	playlists := make([]Playlist, 0, len(body.Items))
	for _, item := range body.Items {
		if item != nil {
			playlists = append(playlists, Playlist{
				ID:       item.ID,
				Name:     item.Name,
				ImageURL: coverURL(item.Images),
				Tracks:   max(item.Items.Total, item.Tracks.Total),
			})
		}
	}
	return playlists, nil
}

// PlaylistTracks returns up to limit songs and leaves out podcasts and local files.
func (s *Session) PlaylistTracks(ctx context.Context, id string, limit int) ([]Track, error) {
	var tracks []Track
	for offset := 0; len(tracks) < limit; offset += playlistLimit {
		var page struct {
			Items []struct {
				Item  *trackBody `json:"item"`
				Track *trackBody `json:"track"` // the name before February 2026
			} `json:"items"`
			Next string `json:"next"`
		}
		query := url.Values{"limit": {strconv.Itoa(playlistLimit)}, "offset": {strconv.Itoa(offset)}}
		if err := s.call(ctx, http.MethodGet, "/playlists/"+url.PathEscape(id)+"/items", query, nil, &page); err != nil {
			return nil, err
		}
		for _, entry := range page.Items {
			item := entry.Item
			if item == nil {
				item = entry.Track
			}
			if item != nil && item.playable() {
				tracks = append(tracks, item.track())
			}
		}
		if page.Next == "" {
			break
		}
	}
	return tracks[:min(len(tracks), limit)], nil
}
