package httpapi

import (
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
