// Package httpapi serves the JSON API and the built web app.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

type Dependencies struct {
	Log       *slog.Logger
	StaticDir string
	Ping      func(context.Context) error
}

type server struct {
	Dependencies
}

func NewHandler(deps Dependencies) http.Handler {
	s := &server{deps}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "This address does not exist.")
	})
	if deps.StaticDir != "" {
		mux.Handle("/", staticFiles(deps.StaticDir))
	}
	return secureHeaders(mux)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.Ping(r.Context()); err != nil {
		s.Log.Error("health check failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "The database does not answer.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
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

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
