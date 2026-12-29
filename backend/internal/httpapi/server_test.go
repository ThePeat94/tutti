package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func get(handler http.Handler, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func TestHealthFollowsDatabase(t *testing.T) {
	var databaseError error
	handler := NewHandler(Dependencies{
		Log:  slog.New(slog.DiscardHandler),
		Ping: func(context.Context) error { return databaseError },
	})

	if got := get(handler, "/api/health").Code; got != http.StatusOK {
		t.Errorf("status = %d, want 200", got)
	}
	databaseError = errors.New("connection refused")
	if got := get(handler, "/api/health").Code; got != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", got)
	}
}

func TestStaticFilesFallBackToTheApp(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"index.html": "<title>Tutti</title>", "assets/app.js": "run()"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	handler := NewHandler(Dependencies{Log: slog.New(slog.DiscardHandler), StaticDir: dir})

	if got := get(handler, "/r/ABCD").Body.String(); !strings.Contains(got, "Tutti") {
		t.Errorf("room address returned %q", got)
	}
	asset := get(handler, "/assets/app.js")
	if asset.Body.String() != "run()" || !strings.Contains(asset.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("asset: %q, %v", asset.Body.String(), asset.Header())
	}
	if got := get(handler, "/api/unknown").Code; got != http.StatusNotFound {
		t.Errorf("unknown API address returned %d", got)
	}
}
