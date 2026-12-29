package spotify

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	searchLimit  = 10 // the maximum for apps in the Personal tier
	pageSize     = 50 // the maximum of Spotify
	maxPlaylists = 200

	maxContextPages = 10

	// LikedSongs is the ID of the playlist that Spotify calls "Liked Songs".
	LikedSongs = "liked"
)

type Track struct {
	ID       string        `json:"id"`
	URI      string        `json:"uri"`
	Title    string        `json:"title"`
	Artists  string        `json:"artists"`
	ImageURL string        `json:"imageUrl"`
	CoverURL string        `json:"coverUrl"` // the same picture in full size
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
		CoverURL: largestURL(t.Album.Images),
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
	return largestURL(images)
}

// largestURL relies on Spotify, which lists the widest picture first.
func largestURL(images []image) string {
	if len(images) == 0 {
		return ""
	}
	return images[0].URL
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
	playlists := []Playlist{}
	for offset := 0; offset < maxPlaylists; offset += pageSize {
		var page struct {
			Items []*struct {
				ID     string  `json:"id"`
				Name   string  `json:"name"`
				Images []image `json:"images"`
				Items  count   `json:"items"`
				Tracks count   `json:"tracks"` // the name before February 2026
			} `json:"items"`
			Next string `json:"next"`
		}
		if err := s.call(ctx, http.MethodGet, "/me/playlists", pageQuery(offset), nil, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if item != nil {
				playlists = append(playlists, Playlist{
					ID:       item.ID,
					Name:     item.Name,
					ImageURL: coverURL(item.Images),
					Tracks:   max(item.Items.Total, item.Tracks.Total),
				})
			}
		}
		if page.Next == "" {
			break
		}
	}
	return playlists, nil
}

// Page is a part of a playlist without podcasts and local files.
type Page struct {
	Tracks []Track
	Total  int
	Next   int // offset of the next page, 0 at the end
}

func (s *Session) PlaylistPage(ctx context.Context, id string, offset int) (Page, error) {
	path := "/playlists/" + url.PathEscape(id) + "/items"
	if id == LikedSongs {
		path = "/me/tracks"
	}
	var body struct {
		Items []struct {
			Item  *trackBody `json:"item"`
			Track *trackBody `json:"track"` // in liked songs, and in playlists before February 2026
		} `json:"items"`
		Total int    `json:"total"`
		Next  string `json:"next"`
	}
	if err := s.call(ctx, http.MethodGet, path, pageQuery(offset), nil, &body); err != nil {
		return Page{}, err
	}
	page := Page{Tracks: []Track{}, Total: body.Total}
	for _, entry := range body.Items {
		item := entry.Item
		if item == nil {
			item = entry.Track
		}
		if item != nil && item.playable() {
			page.Tracks = append(page.Tracks, item.track())
		}
	}
	if body.Next != "" {
		page.Next = offset + pageSize
	}
	return page, nil
}

// PlaylistTracks returns up to limit songs from the page at offset on. They
// begin with the song start, if it is on that page.
func (s *Session) PlaylistTracks(ctx context.Context, id string, offset int, start string, limit int) ([]Track, error) {
	page, err := s.PlaylistPage(ctx, id, offset)
	if err != nil {
		return nil, err
	}
	first := slices.IndexFunc(page.Tracks, func(track Track) bool { return track.ID == start })
	tracks := page.Tracks[max(0, first):]
	for page.Next > 0 && len(tracks) < limit {
		if page, err = s.PlaylistPage(ctx, id, page.Next); err != nil {
			return nil, err
		}
		tracks = append(tracks, page.Tracks...)
	}
	return tracks[:min(len(tracks), limit)], nil
}

// ShuffledTracks returns the songs of a playlist in a random order. A long one
// would take too many requests, so only some of its pages take part.
func (s *Session) ShuffledTracks(ctx context.Context, id string) ([]Track, error) {
	first, err := s.PlaylistPage(ctx, id, 0)
	if err != nil {
		return nil, err
	}
	var offsets []int
	for offset := pageSize; offset < first.Total; offset += pageSize {
		offsets = append(offsets, offset)
	}
	rand.Shuffle(len(offsets), func(i, j int) { offsets[i], offsets[j] = offsets[j], offsets[i] })
	offsets = offsets[:min(len(offsets), maxContextPages-1)]

	pages, failures := make([]Page, len(offsets)), make([]error, len(offsets))
	var loading sync.WaitGroup
	for i, offset := range offsets {
		loading.Go(func() { pages[i], failures[i] = s.PlaylistPage(ctx, id, offset) })
	}
	loading.Wait()
	if err := errors.Join(failures...); err != nil {
		return nil, err
	}
	tracks := first.Tracks
	for _, page := range pages {
		tracks = append(tracks, page.Tracks...)
	}
	rand.Shuffle(len(tracks), func(i, j int) { tracks[i], tracks[j] = tracks[j], tracks[i] })
	return tracks, nil
}

// ContextTracks returns what follows a song in the playlist that an app plays,
// or any songs of it if the app plays them in a random order. Other contexts,
// like albums and artists, have no songs here.
func (s *Session) ContextTracks(ctx context.Context, uri string, after Track, shuffled bool, limit int) ([]Track, error) {
	id, ok := playlistID(uri)
	if !ok {
		return nil, nil
	}
	if shuffled {
		tracks, err := s.ShuffledTracks(ctx, id)
		return tracks[:min(len(tracks), limit)], err
	}
	for offset := 0; offset < maxContextPages*pageSize; offset += pageSize {
		page, err := s.PlaylistPage(ctx, id, offset)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(page.Tracks, func(track Track) bool { return track.ID == after.ID }) {
			tracks, err := s.PlaylistTracks(ctx, id, offset, after.ID, limit+1)
			return tracks[min(len(tracks), 1):], err
		}
		if page.Next == 0 {
			break
		}
	}
	return nil, nil
}

func playlistID(uri string) (id string, ok bool) {
	parts := strings.Split(uri, ":")
	switch last := len(parts) - 1; {
	case last < 1:
		return "", false
	case slices.Contains(parts, "collection"):
		return LikedSongs, true
	case parts[last-1] == "playlist":
		return parts[last], true
	}
	return "", false
}

func pageQuery(offset int) url.Values {
	return url.Values{"limit": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(offset)}}
}
