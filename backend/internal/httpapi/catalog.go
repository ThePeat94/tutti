package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
	"github.com/ThePeat94/spotify-sync/internal/store"
)

type trackBody struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Artists    string `json:"artists"`
	ImageURL   string `json:"imageUrl"`
	CoverURL   string `json:"coverUrl"`
	DurationMs int64  `json:"durationMs"`
}

type playlistBody struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl"`
	Tracks   int    `json:"tracks"`
}

type deviceBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

func toTrackBody(track spotify.Track) trackBody {
	return trackBody{ID: track.ID, Title: track.Title, Artists: track.Artists, ImageURL: track.ImageURL, CoverURL: track.CoverURL, DurationMs: track.Duration.Milliseconds()}
}

var trackLink = regexp.MustCompile(`(?:open\.spotify\.com/(?:intl-[a-z]+/)?track/|spotify:track:)([A-Za-z0-9]+)`)

// search also accepts the link that "Copy song link" in Spotify gives.
func (s *server) search(w http.ResponseWriter, r *http.Request, user store.User) {
	text := strings.TrimSpace(r.URL.Query().Get("q"))
	var tracks []spotify.Track
	var err error
	if link := trackLink.FindStringSubmatch(text); link != nil {
		var track spotify.Track
		if track, err = s.Accounts.Spotify(user.ID).Track(r.Context(), link[1]); err == nil {
			tracks = []spotify.Track{track}
		}
	} else if text != "" {
		tracks, err = s.Accounts.Spotify(user.ID).Search(r.Context(), text)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.toTrackBodies(tracks))
}

func (s *server) toTrackBodies(tracks []spotify.Track) []trackBody {
	s.seen.add(tracks)
	body := make([]trackBody, len(tracks))
	for i, track := range tracks {
		body[i] = toTrackBody(track)
	}
	return body
}

type pageBody struct {
	Tracks []trackBody `json:"tracks"`
	Total  int         `json:"total"`
	Next   int         `json:"next"`
}

func (s *server) playlistTracks(w http.ResponseWriter, r *http.Request, user store.User) {
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	page, err := s.Accounts.Spotify(user.ID).PlaylistPage(r.Context(), r.PathValue("id"), max(0, offset))
	if err != nil {
		s.failPlaylist(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pageBody{Tracks: s.toTrackBodies(page.Tracks), Total: page.Total, Next: page.Next})
}

// failPlaylist explains why some playlists stay closed, like the ones that
// Spotify makes for a person.
func (s *server) failPlaylist(w http.ResponseWriter, err error) {
	var refused *spotify.APIError
	aboutPerson := errors.Is(err, spotify.ErrNotAllowed) || errors.Is(err, spotify.ErrPremiumRequired)
	if !aboutPerson && errors.As(err, &refused) && (refused.Status == http.StatusNotFound || refused.Status == http.StatusForbidden) {
		writeError(w, http.StatusNotFound, "playlist_unavailable", "Spotify does not share the songs of this playlist with other apps.")
		return
	}
	s.fail(w, err)
}

func (s *server) playlists(w http.ResponseWriter, r *http.Request, user store.User) {
	playlists, err := s.Accounts.Spotify(user.ID).Playlists(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	body := make([]playlistBody, len(playlists))
	for i, playlist := range playlists {
		body[i] = playlistBody(playlist)
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) devices(w http.ResponseWriter, r *http.Request, user store.User) {
	devices, err := s.Accounts.Spotify(user.ID).Devices(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	body := make([]deviceBody, len(devices))
	for i, device := range devices {
		body[i] = deviceBody(device)
	}
	writeJSON(w, http.StatusOK, body)
}
