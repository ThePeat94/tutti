package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ThePeat94/spotify-sync/internal/store"
)

func TestHealthShowsVersionAndFollowsDatabase(t *testing.T) {
	db := store.OpenTest(t)
	handler := NewHandler(Dependencies{Log: slog.New(slog.DiscardHandler), Store: db, Version: "1.2.3"})
	health := func() *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/health", nil))
		return recorder
	}

	if got := health(); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"version":"1.2.3"`) {
		t.Errorf("health = %d %s", got.Code, got.Body)
	}
	db.Close()
	if got := health(); got.Code != http.StatusServiceUnavailable {
		t.Errorf("without a database: %d", got.Code)
	}
}
