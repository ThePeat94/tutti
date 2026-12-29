// Package httpapi serves the JSON API and the built web app.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ThePeat94/spotify-sync/internal/accounts"
	"github.com/ThePeat94/spotify-sync/internal/room"
	"github.com/ThePeat94/spotify-sync/internal/spotify"
	"github.com/ThePeat94/spotify-sync/internal/store"
)

const maxBodyBytes = 64 << 10

type Dependencies struct {
	Log           *slog.Logger
	Version       string
	StaticDir     string
	SecureCookies bool
	Store         *store.Store
	Accounts      *accounts.Accounts
	Rooms         *room.Manager
	// Closing ends the live connections when it is done, because a shutdown
	// would wait for them forever.
	Closing context.Context
}

type server struct {
	Dependencies
	seen trackCache
}

func NewHandler(deps Dependencies) http.Handler {
	s := &server{Dependencies: deps}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)

	mux.HandleFunc("GET /api/auth/login", s.login)
	mux.HandleFunc("GET /api/auth/callback", s.loginCallback)
	mux.HandleFunc("POST /api/auth/logout", s.logout)

	mux.HandleFunc("GET /api/me", s.signedIn(s.me))
	mux.HandleFunc("GET /api/search", s.signedIn(s.search))
	mux.HandleFunc("GET /api/playlists", s.signedIn(s.playlists))
	mux.HandleFunc("GET /api/playlists/{id}/tracks", s.signedIn(s.playlistTracks))
	mux.HandleFunc("GET /api/devices", s.signedIn(s.devices))

	mux.HandleFunc("POST /api/rooms", s.signedIn(s.createRoom))
	mux.HandleFunc("POST /api/rooms/{code}/join", s.signedIn(s.joinRoom))
	mux.HandleFunc("POST /api/rooms/{code}/leave", s.inRoom(s.leaveRoom))
	mux.HandleFunc("GET /api/rooms/{code}/events", s.inRoom(s.roomEvents))
	mux.HandleFunc("POST /api/rooms/{code}/play", s.inRoom(s.play))
	mux.HandleFunc("POST /api/rooms/{code}/pause", s.inRoom(s.pause))
	mux.HandleFunc("POST /api/rooms/{code}/skip", s.inRoom(s.skip))
	mux.HandleFunc("POST /api/rooms/{code}/seek", s.inRoom(s.seek))
	mux.HandleFunc("POST /api/rooms/{code}/rejoin", s.inRoom(s.rejoin))
	mux.HandleFunc("POST /api/rooms/{code}/queue", s.inRoom(s.addToQueue))
	mux.HandleFunc("POST /api/rooms/{code}/queue/shuffle", s.inRoom(s.shuffle))
	mux.HandleFunc("DELETE /api/rooms/{code}/queue", s.inRoom(s.clearQueue))
	mux.HandleFunc("DELETE /api/rooms/{code}/queue/{item}", s.inRoom(s.removeFromQueue))
	mux.HandleFunc("POST /api/rooms/{code}/queue/{item}/play", s.inRoom(s.jump))
	mux.HandleFunc("POST /api/rooms/{code}/queue/{item}/move", s.inRoom(s.moveInQueue))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "This address does not exist.")
	})
	if deps.StaticDir != "" {
		mux.Handle("/", staticFiles(deps.StaticDir))
	}
	return secureHeaders(http.NewCrossOriginProtection().Handler(mux))
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Ping(r.Context()); err != nil {
		s.Log.Error("health check failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "The database does not answer.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.Version})
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https: data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Code: code, Message: message})
}

// fail translates errors into something the person in front of the app can act on.
func (s *server) fail(w http.ResponseWriter, err error) {
	var limit *spotify.RateLimitError
	switch {
	case errors.Is(err, room.ErrUnknownRoom):
		writeError(w, http.StatusNotFound, "unknown_room", "This room does not exist anymore.")
	case errors.Is(err, room.ErrRoomFull):
		writeError(w, http.StatusConflict, "room_full", "This room is full. Up to five people can listen together.")
	case errors.Is(err, room.ErrNotInRoom):
		writeError(w, http.StatusForbidden, "not_in_room", "Join the room first.")
	case errors.Is(err, room.ErrUnknownItem):
		writeError(w, http.StatusConflict, "unknown_item", "This song is no longer in the queue.")
	case errors.Is(err, room.ErrQueueFull):
		writeError(w, http.StatusConflict, "queue_full", "Your queue is full. Remove some of your songs to add new ones.")
	case errors.Is(err, spotify.ErrLoginExpired):
		writeError(w, http.StatusForbidden, "login_expired", "Your Spotify login has expired. Log in again.")
	case errors.Is(err, spotify.ErrNotAllowed):
		writeError(w, http.StatusForbidden, "not_allowed", "Your Spotify account is not on the allowlist of this server. Ask its owner to add you.")
	case errors.Is(err, spotify.ErrPremiumRequired):
		writeError(w, http.StatusForbidden, "no_premium", "Listening together needs Spotify Premium.")
	case errors.As(err, &limit) && limit.Quota:
		writeError(w, http.StatusServiceUnavailable, "quota_exceeded", "Spotify allows this server no more requests for now. The music goes on, but searching has to wait.")
	case errors.As(err, &limit):
		writeError(w, http.StatusServiceUnavailable, "rate_limited", "Spotify gets too many requests right now. Try again in a minute.")
	case errors.Is(err, context.Canceled): // someone has changed their mind, and nobody reads the answer
		writeError(w, http.StatusServiceUnavailable, "canceled", "This request was canceled.")
	default:
		s.Log.Error("request failed", "error", err)
		writeError(w, http.StatusBadGateway, "failed", "That did not work. Try again.")
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func readJSON[T any](w http.ResponseWriter, r *http.Request) (body T, ok bool) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "The request is not valid.")
		return body, false
	}
	return body, true
}
