package fakespotify

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

type person struct {
	ID, Name string
	Device   spotify.Device
	Latency  time.Duration
}

// Everyone can log in without a password. Their apps react at different speeds.
var people = []person{
	{"ada", "Ada", spotify.Device{ID: "ada-phone", Name: "Ada's iPhone", Type: "Smartphone"}, 300 * time.Millisecond},
	{"ben", "Ben", spotify.Device{ID: "ben-laptop", Name: "Ben's laptop", Type: "Computer"}, 900 * time.Millisecond},
	{"cleo", "Cleo", spotify.Device{ID: "cleo-phone", Name: "Cleo's Pixel", Type: "Smartphone"}, 600 * time.Millisecond},
	{"dana", "Dana", spotify.Device{ID: "dana-tablet", Name: "Dana's iPad", Type: "Tablet"}, 450 * time.Millisecond},
	{"emil", "Emil", spotify.Device{ID: "emil-desktop", Name: "Emil's desktop", Type: "Computer"}, 700 * time.Millisecond},
}

// Server offers the part of the Spotify Web API that Tutti uses.
type Server struct {
	Scopes string // what a login allows, everything that was asked for if empty

	players map[string]*Player
	mux     *http.ServeMux

	mu       sync.Mutex
	requests map[string]int
}

func NewServer() *Server {
	s := &Server{players: map[string]*Player{}, mux: http.NewServeMux(), requests: map[string]int{}}
	for _, person := range people {
		player := &Player{Latency: person.Latency, Lookup: findTrack}
		player.Open(person.Device, true)
		s.players[person.ID] = player
	}

	s.mux.HandleFunc("GET /authorize", s.authorize)
	s.mux.HandleFunc("POST /api/token", s.token)
	s.mux.HandleFunc("GET /v1/me", s.user(s.me))
	s.mux.HandleFunc("GET /v1/search", s.user(s.search))
	s.mux.HandleFunc("GET /v1/tracks/{id}", s.user(s.track))
	s.mux.HandleFunc("GET /v1/me/playlists", s.user(s.playlists))
	s.mux.HandleFunc("GET /v1/me/tracks", s.user(s.savedTracks))
	s.mux.HandleFunc("GET /v1/playlists/{id}/items", s.user(s.playlistItems))
	s.mux.HandleFunc("GET /v1/me/player", s.user(s.playback))
	s.mux.HandleFunc("GET /v1/me/player/queue", s.user(s.queue))
	s.mux.HandleFunc("GET /v1/me/player/devices", s.user(s.devices))
	s.mux.HandleFunc("PUT /v1/me/player/play", s.user(s.play))
	s.mux.HandleFunc("POST /v1/me/player/next", s.command(func(p *Player, r *http.Request) error { return p.Next(r.Context()) }))
	s.mux.HandleFunc("PUT /v1/me/player/pause", s.command(func(p *Player, r *http.Request) error { return p.Pause(r.Context()) }))
	s.mux.HandleFunc("PUT /v1/me/player/seek", s.command(func(p *Player, r *http.Request) error {
		return p.Seek(r.Context(), milliseconds(r.URL.Query().Get("position_ms")))
	}))
	s.mux.HandleFunc("PUT /v1/me/player/shuffle", s.command(func(p *Player, r *http.Request) error { return p.PlayInOrder(r.Context()) }))
	s.mux.HandleFunc("PUT /v1/me/player/repeat", s.command(func(p *Player, r *http.Request) error { return p.StopRepeating(r.Context()) }))
	s.mux.HandleFunc("POST /people/{id}/{action}", s.act)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests[r.URL.Path]++
	s.mu.Unlock()
	s.mux.ServeHTTP(w, r)
}

// Requests counts the requests to a path.
func (s *Server) Requests(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[path]
}

var loginPage = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>Fake Spotify login</title>
<style>body{font:18px/1.5 system-ui;max-width:26rem;margin:4rem auto;padding:0 1rem}a{display:block;padding:.75rem 0}</style>
<h1>Who are you?</h1>
<p>This page stands in for the Spotify login. Nobody here is real.</p>
{{range .}}<a href="{{.URL}}">Continue as {{.Name}}</a>{{end}}
</html>`))

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	type choice struct{ Name, URL string }
	var choices []choice
	for _, person := range people {
		code := person.ID + " " + r.URL.Query().Get("scope")
		query := url.Values{"code": {code}, "state": {r.URL.Query().Get("state")}}
		choices = append(choices, choice{person.Name, r.URL.Query().Get("redirect_uri") + "?" + query.Encode()})
	}
	_ = loginPage.Execute(w, choices)
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	id, scope, _ := strings.Cut(r.FormValue("code"), " ")
	if s.Scopes != "" {
		scope = s.Scopes
	}
	if id == "" {
		id = strings.TrimPrefix(r.FormValue("refresh_token"), "refresh-")
	}
	if s.players[id] == nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	reply(w, http.StatusOK, map[string]any{"access_token": "access-" + id, "refresh_token": "refresh-" + id, "expires_in": 3600, "scope": scope})
}

func (s *Server) user(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer access-")
		if s.players[id] == nil {
			replyError(w, http.StatusUnauthorized, "Invalid access token", "")
			return
		}
		next(w, r, id)
	}
}

func (s *Server) command(run func(*Player, *http.Request) error) http.HandlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request, id string) {
		if err := run(s.players[id], r); errors.Is(err, spotify.ErrNoDevice) {
			replyError(w, http.StatusNotFound, "Player command failed: No active device found", "NO_ACTIVE_DEVICE")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request, id string) {
	for _, person := range people {
		if person.ID == id {
			reply(w, http.StatusOK, map[string]any{"id": id, "display_name": person.Name, "images": []any{}})
		}
	}
}

func (s *Server) search(w http.ResponseWriter, r *http.Request, _ string) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 10 {
		replyError(w, http.StatusBadRequest, "Invalid limit", "")
		return
	}
	text := strings.ToLower(r.URL.Query().Get("q"))
	items := []any{}
	for _, track := range catalog {
		if len(items) < limit && strings.Contains(strings.ToLower(track.Title+" "+track.Artists), text) {
			items = append(items, trackJSON(track))
		}
	}
	reply(w, http.StatusOK, map[string]any{"tracks": map[string]any{"items": items}})
}

func (s *Server) track(w http.ResponseWriter, r *http.Request, _ string) {
	if track := findTrack("spotify:track:" + r.PathValue("id")); track.ID != "" {
		reply(w, http.StatusOK, trackJSON(track))
		return
	}
	replyError(w, http.StatusNotFound, "Resource not found", "")
}

func (s *Server) playlists(w http.ResponseWriter, _ *http.Request, _ string) {
	items := []any{}
	for _, playlist := range playlists {
		items = append(items, map[string]any{
			"id": playlist.id, "name": playlist.name, "items": map[string]int{"total": len(playlist.tracks())},
			"images": []any{map[string]any{"url": cover(playlist.name), "width": 300}},
		})
	}
	reply(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) playlistItems(w http.ResponseWriter, r *http.Request, _ string) {
	index := slices.IndexFunc(playlists, func(p playlist) bool { return p.id == r.PathValue("id") })
	if index < 0 {
		replyError(w, http.StatusNotFound, "Resource not found", "")
		return
	}
	replyPage(w, r, "item", playlists[index].tracks())
}

func (s *Server) savedTracks(w http.ResponseWriter, r *http.Request, _ string) {
	liked := slices.Clone(catalog)
	slices.Reverse(liked)
	replyPage(w, r, "track", liked)
}

func replyPage(w http.ResponseWriter, r *http.Request, key string, tracks []spotify.Track) {
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	end := min(offset+limit, len(tracks))
	items := []any{}
	for _, track := range tracks[min(offset, end):end] {
		items = append(items, map[string]any{key: trackJSON(track)})
	}
	var next any
	if end < len(tracks) {
		next = "more"
	}
	reply(w, http.StatusOK, map[string]any{"items": items, "total": len(tracks), "next": next})
}

func (s *Server) playback(w http.ResponseWriter, r *http.Request, id string) {
	seen, _ := s.players[id].Playback(r.Context())
	if seen == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	body := map[string]any{
		"device": seen.Device, "is_playing": seen.Playing, "progress_ms": seen.Position.Milliseconds(),
		"shuffle_state": seen.Shuffle, "repeat_state": "off", "item": nil, "context": nil,
	}
	if seen.Repeat {
		body["repeat_state"] = "context"
	}
	if seen.Context != "" {
		body["context"] = map[string]string{"uri": seen.Context}
	}
	if seen.Track.ID != "" {
		body["item"] = trackJSON(seen.Track)
	}
	reply(w, http.StatusOK, body)
}

func (s *Server) queue(w http.ResponseWriter, r *http.Request, id string) {
	queue, _ := s.players[id].Queue(r.Context())
	items := make([]any, len(queue.Next))
	for i, track := range queue.Next {
		items[i] = trackJSON(track)
	}
	body := map[string]any{"currently_playing": nil, "queue": items}
	if queue.Current.ID != "" {
		body["currently_playing"] = trackJSON(queue.Current)
	}
	reply(w, http.StatusOK, body)
}

func (s *Server) devices(w http.ResponseWriter, r *http.Request, id string) {
	devices, _ := s.players[id].Devices(r.Context())
	reply(w, http.StatusOK, map[string]any{"devices": append([]spotify.Device{}, devices...)})
}

func (s *Server) play(w http.ResponseWriter, r *http.Request, id string) {
	var body struct {
		URIs       []string `json:"uris"`
		PositionMs int64    `json:"position_ms"`
	}
	err := json.NewDecoder(r.Body).Decode(&body)
	if errors.Is(err, io.EOF) {
		s.command(func(p *Player, r *http.Request) error { return p.Resume(r.Context()) })(w, r)
		return
	}
	if err != nil || len(body.URIs) == 0 {
		replyError(w, http.StatusBadRequest, "Malformed json", "")
		return
	}
	s.command(func(p *Player, r *http.Request) error {
		return p.Play(r.Context(), body.URIs, time.Duration(body.PositionMs)*time.Millisecond, r.URL.Query().Get("device_id"))
	})(w, r)
}

// act lets a test press the buttons in someone's Spotify app.
func (s *Server) act(w http.ResponseWriter, r *http.Request) {
	index := slices.IndexFunc(people, func(p person) bool { return p.ID == r.PathValue("id") })
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	player := s.players[people[index].ID]
	switch r.PathValue("action") {
	case "pause":
		player.PressPause()
	case "play":
		player.PressPlay()
	case "next":
		player.PressNext()
	case "previous":
		player.PressPrevious()
	case "seek":
		player.Drag(milliseconds(r.URL.Query().Get("position_ms")))
	case "queue":
		player.AddToQueue(findTrack("spotify:track:" + r.URL.Query().Get("track")))
	case "start":
		index := slices.IndexFunc(playlists, func(p playlist) bool { return p.id == r.URL.Query().Get("playlist") })
		if index < 0 {
			http.NotFound(w, r)
			return
		}
		player.Start("spotify:playlist:"+playlists[index].id, playlists[index].tracks(), 0)
	case "close":
		player.Close()
	case "open":
		player.Open(people[index].Device, false)
	case "reset":
		player.Reset()
		player.Open(people[index].Device, true)
	default:
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func trackJSON(track spotify.Track) map[string]any {
	return map[string]any{
		"id": track.ID, "uri": track.URI, "type": "track", "name": track.Title, "duration_ms": track.Duration.Milliseconds(),
		"artists": []any{map[string]string{"name": track.Artists}},
		"album":   map[string]any{"images": []any{map[string]any{"url": track.CoverURL, "width": 640}, map[string]any{"url": track.ImageURL, "width": 300}}},
	}
}

func milliseconds(text string) time.Duration {
	value, _ := strconv.ParseInt(text, 10, 64)
	return time.Duration(value) * time.Millisecond
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func replyError(w http.ResponseWriter, status int, message, reason string) {
	reply(w, status, map[string]any{"error": map[string]any{"status": status, "message": message, "reason": reason}})
}

func cover(seed string) string {
	hash := 0
	for _, char := range seed {
		hash = (hash*31 + int(char)) % 9973
	}
	hue := hash % 360
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 300"><rect width="300" height="300" fill="hsl(%d 55%% 32%%)"/><circle cx="%d" cy="%d" r="%d" fill="hsl(%d 80%% 66%%)"/><rect x="%d" width="%d" height="300" fill="hsl(%d 70%% 52%%)" opacity=".75"/></svg>`,
		hue, 60+hash%180, 60+hash/7%180, 50+hash%70, (hue+50)%360, hash/3%220, 20+hash%60, (hue+200)%360)
	return "data:image/svg+xml," + url.PathEscape(svg)
}
