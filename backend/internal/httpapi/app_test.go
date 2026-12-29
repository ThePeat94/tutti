package httpapi

import (
	"bytes"
	"encoding/json"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/accounts"
	"github.com/ThePeat94/spotify-sync/internal/fakespotify"
	"github.com/ThePeat94/spotify-sync/internal/room"
	"github.com/ThePeat94/spotify-sync/internal/spotify"
	"github.com/ThePeat94/spotify-sync/internal/store"
)

type app struct {
	*testing.T
	url  string
	fake *fakespotify.Server
}

func startApp(t *testing.T) *app {
	t.Helper()
	db := store.OpenTest(t)
	simulation := fakespotify.NewServer()
	fake := httptest.NewServer(simulation)
	t.Cleanup(fake.Close)

	server := httptest.NewUnstartedServer(nil)
	url := "http://" + server.Listener.Addr().String()
	users := accounts.New(db, spotify.NewClient(spotify.Config{
		AccountsURL: fake.URL, APIURL: fake.URL + "/v1", RedirectURL: url + "/api/auth/callback",
	}))
	log := slog.New(slog.DiscardHandler)
	rooms, err := room.Open(t.Context(), db, func(id string) room.Player { return users.Spotify(id) }, log)
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = NewHandler(Dependencies{Log: log, Store: db, Accounts: users, Rooms: rooms, Closing: t.Context()})
	server.Start()
	t.Cleanup(server.Close)
	return &app{t, url, simulation}
}

type visitor struct {
	*app
	client *http.Client
}

func (a *app) visitor() *visitor {
	jar, _ := cookiejar.New(nil)
	return &visitor{a, &http.Client{Jar: jar, Timeout: 10 * time.Second}}
}

var loginLinks = regexp.MustCompile(`href="([^"]+)"`)

// login clicks through the login page like a person would.
func (a *app) login(name string) *visitor {
	a.Helper()
	v := a.visitor()
	page := v.get("/api/auth/login?next=/")
	for _, link := range loginLinks.FindAllStringSubmatch(page, -1) {
		if strings.Contains(link[1], "code="+name) {
			response, err := v.client.Get(html.UnescapeString(link[1]))
			if err != nil {
				a.Fatal(err)
			}
			_ = response.Body.Close()
			return v
		}
	}
	a.Fatalf("no login link for %s in %s", name, page)
	return nil
}

func (v *visitor) get(path string) string {
	v.Helper()
	response, err := v.client.Get(v.url + path)
	if err != nil {
		v.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return string(body)
}

func (v *visitor) send(method, path string, body any, wantStatus int) map[string]any {
	v.Helper()
	encoded, _ := json.Marshal(body)
	request, _ := http.NewRequest(method, v.url+path, bytes.NewReader(encoded))
	response, err := v.client.Do(request)
	if err != nil {
		v.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	if response.StatusCode != wantStatus {
		v.Fatalf("%s %s: %d %s", method, path, response.StatusCode, content)
	}
	result := map[string]any{}
	_ = json.Unmarshal(content, &result)
	return result
}
