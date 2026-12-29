package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}

	if got := get("/r/ABCD").Body.String(); !strings.Contains(got, "Tutti") {
		t.Errorf("room address returned %q", got)
	}
	asset := get("/assets/app.js")
	if asset.Body.String() != "run()" || !strings.Contains(asset.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("asset: %q, %v", asset.Body.String(), asset.Header())
	}
	if got := get("/api/unknown").Code; got != http.StatusNotFound {
		t.Errorf("unknown API address returned %d", got)
	}
}
