package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestSearchFindsTextAndLinks(t *testing.T) {
	ada := startApp(t).login("ada")
	for _, query := range []string{"copper", "https%3A%2F%2Fopen.spotify.com%2Fintl-de%2Ftrack%2Fdemo8%3Fsi%3Dabc"} {
		if got := ada.get("/api/search?q=" + query); !strings.Contains(got, "Copper Sky") {
			t.Errorf("%s: %s", query, got)
		}
	}
}

func TestPlaylistsCanBeOpened(t *testing.T) {
	ada := startApp(t).login("ada")
	for id, want := range map[string]float64{"friday": 8, "liked": 16} {
		page := ada.send("GET", "/api/playlists/"+id+"/tracks", nil, http.StatusOK)
		if tracks := page["tracks"].([]any); page["total"] != want || float64(len(tracks)) != want || page["next"] != 0.0 {
			t.Errorf("%s: %d of %v songs, next = %v", id, len(tracks), page["total"], page["next"])
		}
	}
	if problem := ada.send("GET", "/api/playlists/unknown/tracks", nil, http.StatusNotFound); problem["code"] != "playlist_unavailable" {
		t.Errorf("unknown playlist: %v", problem)
	}
}

func TestKnownSongsAreAddedWithoutAnotherRequest(t *testing.T) {
	a := startApp(t)
	ada := a.login("ada")
	code := ada.send("POST", "/api/rooms", nil, http.StatusCreated)["code"].(string)
	ada.send("GET", "/api/playlists/friday/tracks", nil, http.StatusOK)
	before := a.fake.Requests("/v1/tracks/demo1")
	ada.send("POST", "/api/rooms/"+code+"/queue", map[string]any{"trackIds": []string{"demo1"}}, http.StatusOK)
	if after := a.fake.Requests("/v1/tracks/demo1"); after != before {
		t.Errorf("%d requests for a song that was on the screen", after-before)
	}
}
