package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
	"github.com/ThePeat94/spotify-sync/internal/store"
)

const (
	sessionCookie   = "tutti_session"
	loginCookie     = "tutti_login"
	sessionLifetime = 90 * 24 * time.Hour
	loginLifetime   = 10 * time.Minute
)

type userHandler func(w http.ResponseWriter, r *http.Request, user store.User)

func (s *server) signedIn(next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "signed_out", "Log in first.")
			return
		}
		user, err := s.Store.UserBySession(r.Context(), cookie.Value)
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusUnauthorized, "signed_out", "Log in first.")
		case err != nil:
			s.fail(w, err)
		case !spotify.Covers(user.Scopes):
			writeError(w, http.StatusUnauthorized, "signed_out", "Tutti has learned something new. Log in again.")
		default:
			next(w, r, user)
		}
	}
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	state := rand.Text()
	s.setCookie(w, loginCookie, state+"|"+localPath(r.URL.Query().Get("next")), loginLifetime)
	http.Redirect(w, r, s.Accounts.LoginURL(state), http.StatusFound)
}

func (s *server) loginCallback(w http.ResponseWriter, r *http.Request) {
	var state, next string
	if cookie, err := r.Cookie(loginCookie); err == nil {
		state, next, _ = strings.Cut(cookie.Value, "|")
	}
	s.setCookie(w, loginCookie, "", -1)
	next = localPath(next)
	returnWith := func(problem string) {
		http.Redirect(w, r, next+"?login="+url.QueryEscape(problem), http.StatusFound)
	}

	query := r.URL.Query()
	if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(query.Get("state"))) != 1 {
		returnWith("failed")
		return
	}
	if query.Get("error") != "" {
		returnWith("cancelled")
		return
	}

	user, err := s.Accounts.Login(r.Context(), query.Get("code"))
	if errors.Is(err, spotify.ErrNotAllowed) {
		returnWith("not_allowed")
		return
	}
	var session string
	if err == nil {
		session, err = s.Store.CreateSession(r.Context(), user.ID, sessionLifetime)
	}
	if err != nil {
		s.Log.Error("login failed", "error", err)
		returnWith("failed")
		return
	}
	s.setCookie(w, sessionCookie, session, sessionLifetime)
	s.Rooms.Returned(user.ID)
	http.Redirect(w, r, next, http.StatusFound)
}

type meBody struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl"`
	Room     string `json:"room"`
}

func (s *server) me(w http.ResponseWriter, _ *http.Request, user store.User) {
	body := meBody{ID: user.ID, Name: user.Name, ImageURL: user.ImageURL}
	if current, ok := s.Rooms.RoomOf(user.ID); ok {
		body.Room = current.Code
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := s.Store.DeleteSession(r.Context(), cookie.Value); err != nil {
			s.fail(w, err)
			return
		}
	}
	s.setCookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) setCookie(w http.ResponseWriter, name, value string, lifetime time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(lifetime.Seconds()),
		HttpOnly: true, Secure: s.SecureCookies, SameSite: http.SameSiteLaxMode,
	})
}

// localPath keeps a prepared link from leading to another website after the login.
func localPath(path string) string {
	parsed, err := url.Parse(path)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") ||
		strings.HasPrefix(parsed.Path, "//") || strings.ContainsAny(parsed.Path, `\|;"`) {
		return "/"
	}
	return parsed.Path
}
