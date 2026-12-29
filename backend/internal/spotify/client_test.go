package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeTokens struct{ renewed int }

func (f *fakeTokens) AccessToken(_ context.Context, renew bool) (string, error) {
	if renew {
		f.renewed++
		return "new", nil
	}
	return "old", nil
}

func serve(t *testing.T, handler http.HandlerFunc) (*Session, *fakeTokens) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	tokens := &fakeTokens{}
	return NewClient(Config{APIURL: server.URL, AccountsURL: server.URL}).Session(tokens), tokens
}

func TestPlaySendsTracksAndPosition(t *testing.T) {
	session, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var got struct {
			URIs       []string `json:"uris"`
			PositionMs int      `json:"position_ms"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Error(err)
		}
		if r.Method != http.MethodPut || r.URL.String() != "/me/player/play?device_id=phone" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		if len(got.URIs) != 2 || got.PositionMs != 1500 {
			t.Errorf("body = %s", body)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := session.Play(t.Context(), []string{"a", "b"}, 1500*time.Millisecond, "phone"); err != nil {
		t.Error(err)
	}
}

func TestPlaybackWithoutActiveDeviceIsNil(t *testing.T) {
	session, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if playback, err := session.Playback(t.Context()); playback != nil || err != nil {
		t.Errorf("playback = %+v, %v", playback, err)
	}
}

func TestPlaybackNamesThePlaylist(t *testing.T) {
	body := `{"device":{"id":"phone","name":"Phone"},"is_playing":true,"progress_ms":1000,"shuffle_state":true,"repeat_state":"context",%s}`
	song := `"context":{"uri":"spotify:playlist:mix"},"item":{"id":"1","uri":"spotify:track:1","type":"track","name":"One","duration_ms":1000}`
	podcast := `"context":null,"item":{"id":"2","uri":"spotify:episode:2","type":"episode","name":"Podcast","duration_ms":1000}`
	answer := ""
	session, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprintf(w, body, answer) })

	answer = song
	if seen, err := session.Playback(t.Context()); err != nil || seen.Context != "spotify:playlist:mix" || seen.Track.ID != "1" || !seen.Shuffle || !seen.Repeat {
		t.Errorf("song: %+v, %v", seen, err)
	}
	answer = podcast
	if seen, err := session.Playback(t.Context()); err != nil || seen.Context != "" || seen.Track.ID != "" || !seen.Playing {
		t.Errorf("podcast: %+v, %v", seen, err)
	}
}

func TestQueueMarksWhatIsNotASong(t *testing.T) {
	session, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method+r.URL.Path != "GET/me/player/queue" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		_, _ = io.WriteString(w, `{"currently_playing":{"id":"0","uri":"spotify:track:0","name":"Zero","duration_ms":1000},"queue":[
			{"id":"1","uri":"spotify:track:1","type":"track","name":"One","duration_ms":1000},
			{"id":"2","uri":"spotify:episode:2","type":"episode","name":"Podcast","duration_ms":1000}]}`)
	})
	queue, err := session.Queue(t.Context())
	if err != nil || queue.Current.ID != "0" || len(queue.Next) != 2 {
		t.Fatalf("queue = %+v, %v", queue, err)
	}
	if song, podcast := queue.Next[0], queue.Next[1]; song.ID != "1" || podcast.ID != "" || podcast.URI != "spotify:episode:2" {
		t.Errorf("queue = %+v", queue)
	}
}

func TestExpiredAccessTokenIsRenewedOnce(t *testing.T) {
	session, tokens := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer old" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	if err := session.Pause(t.Context()); err != nil || tokens.renewed != 1 {
		t.Errorf("renewed %d times, %v", tokens.renewed, err)
	}
}

func TestRateLimitStopsFurtherRequests(t *testing.T) {
	requests := 0
	session, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	for range 3 {
		var limit *RateLimitError
		if err := session.Pause(t.Context()); !errors.As(err, &limit) || time.Until(limit.Until) < 25*time.Second {
			t.Errorf("error = %v", err)
		}
	}
	if requests != 1 {
		t.Errorf("%d requests reached Spotify", requests)
	}
}

func TestAnExceededQuotaStopsRequestsForLonger(t *testing.T) {
	session, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":{"status":429,"message":"API quota exceeded","reason":"QUOTA_EXCEEDED"}}`)
	})
	var limit *RateLimitError
	if err := session.Pause(t.Context()); !errors.As(err, &limit) || !limit.Quota || time.Until(limit.Until) < 10*time.Minute {
		t.Errorf("error = %v", err)
	}
}

func TestErrorsNameTheCause(t *testing.T) {
	for _, test := range []struct {
		status int
		body   string
		want   error
	}{
		{404, `{"error":{"status":404,"message":"Player command failed: No active device found","reason":"NO_ACTIVE_DEVICE"}}`, ErrNoDevice},
		{404, `{"error":{"status":404,"message":"Device not found"}}`, ErrNoDevice},
		{403, `{"error":{"status":403,"message":"Player command failed: Premium required","reason":"PREMIUM_REQUIRED"}}`, ErrPremiumRequired},
		{403, `Check settings on developer.spotify.com/dashboard, the user may not be registered.`, ErrNotAllowed},
	} {
		session, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
			_, _ = io.WriteString(w, test.body)
		})
		if err := session.Seek(t.Context(), 0); !errors.Is(err, test.want) {
			t.Errorf("%s: got %v", test.body, err)
		}
	}
}

func TestPausingOrResumingTwiceIsFine(t *testing.T) {
	session, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error":{"status":403,"message":"Player command failed: Restriction violated","reason":"UNKNOWN"}}`)
	})
	if err := session.Pause(t.Context()); err != nil {
		t.Error(err)
	}
	if err := session.Resume(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestResumeAndNextKeepTheLoadedSongs(t *testing.T) {
	var requests []string
	session, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, r.Method+" "+r.URL.String()+string(body))
		w.WriteHeader(http.StatusNoContent)
	})
	if err := errors.Join(session.Resume(t.Context()), session.Next(t.Context())); err != nil {
		t.Error(err)
	}
	if want := []string{"PUT /me/player/play", "POST /me/player/next"}; !slices.Equal(requests, want) {
		t.Errorf("requests = %q", requests)
	}
}

func TestPlaylistTracksReadsAllPagesAndSkipsPodcasts(t *testing.T) {
	session, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/playlists/mix/items" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("offset") == "0" {
			_, _ = io.WriteString(w, `{"next":"more","items":[
				{"item":{"id":"1","uri":"spotify:track:1","type":"track","name":"One","duration_ms":1000,"artists":[{"name":"A"},{"name":"B"}]}},
				{"item":{"id":"2","uri":"spotify:episode:2","type":"episode","name":"Podcast","duration_ms":1000}},
				{"item":null}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"next":null,"items":[{"track":{"id":"3","uri":"spotify:track:3","type":"track","name":"Three","duration_ms":1000}}]}`)
	})
	tracks, err := session.PlaylistTracks(t.Context(), "mix", 0, "", 100)
	if err != nil || len(tracks) != 2 || tracks[0].Artists != "A, B" || tracks[1].Title != "Three" {
		t.Errorf("tracks = %+v, %v", tracks, err)
	}
}

// longPlaylist answers with pages of songs that are named after their place.
func longPlaylist(t *testing.T, total int) (session *Session, requests *atomic.Int32) {
	requests = &atomic.Int32{}
	session, _ = serve(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		items := []string{}
		for place := offset; place < min(offset+pageSize, total); place++ {
			items = append(items, fmt.Sprintf(`{"item":{"id":"%d","type":"track","duration_ms":1000}}`, place))
		}
		next := "null"
		if offset+pageSize < total {
			next = `"more"`
		}
		_, _ = fmt.Fprintf(w, `{"total":%d,"next":%s,"items":[%s]}`, total, next, strings.Join(items, ","))
	})
	return session, requests
}

func place(track Track) int {
	place, _ := strconv.Atoi(track.ID)
	return place
}

func TestPlaylistTracksBeginWithASong(t *testing.T) {
	session, requests := longPlaylist(t, 400)
	tracks, err := session.PlaylistTracks(t.Context(), "mix", 200, "230", 100)
	if err != nil || len(tracks) != 100 || tracks[0].ID != "230" || tracks[99].ID != "329" {
		t.Errorf("%d tracks from %+v, %v", len(tracks), tracks[:min(1, len(tracks))], err)
	}
	if got := requests.Load(); got != 3 {
		t.Errorf("%d requests", got)
	}
}

func TestContextTracksGoOnAfterASong(t *testing.T) {
	session, requests := longPlaylist(t, 400)
	tracks, err := session.ContextTracks(t.Context(), "spotify:playlist:mix", Track{ID: "130"}, false, 100)
	if err != nil || len(tracks) != 100 || tracks[0].ID != "131" || tracks[99].ID != "230" {
		t.Errorf("%d tracks from %+v, %v", len(tracks), tracks[:min(1, len(tracks))], err)
	}
	if tracks, err = session.ContextTracks(t.Context(), "spotify:playlist:mix", Track{ID: "399"}, false, 100); err != nil || len(tracks) != 0 {
		t.Errorf("after the last song: %d tracks, %v", len(tracks), err)
	}
	if tracks, err = session.ContextTracks(t.Context(), "spotify:playlist:mix", Track{ID: "unknown"}, false, 100); err != nil || len(tracks) != 0 {
		t.Errorf("after an unknown song: %d tracks, %v", len(tracks), err)
	}
	if tracks, err = session.ContextTracks(t.Context(), "spotify:playlist:mix", Track{ID: "1"}, true, 100); err != nil || len(tracks) != 100 {
		t.Errorf("in a random order: %d tracks, %v", len(tracks), err)
	}
	requests.Store(0)
	for _, uri := range []string{"", "spotify:album:1", "spotify:artist:1"} {
		if tracks, err := session.ContextTracks(t.Context(), uri, Track{ID: "1"}, false, 100); err != nil || len(tracks) != 0 || requests.Load() != 0 {
			t.Errorf("%q: %d tracks, %d requests, %v", uri, len(tracks), requests.Load(), err)
		}
	}
}

func TestPlaylistID(t *testing.T) {
	for uri, want := range map[string]string{
		"spotify:playlist:mix":          "mix",
		"spotify:user:ada:playlist:mix": "mix",
		"spotify:user:ada:collection":   LikedSongs,
		"spotify:collection:tracks":     LikedSongs,
		"spotify:album:1":               "",
		"nonsense":                      "",
	} {
		if id, ok := playlistID(uri); id != want || ok != (want != "") {
			t.Errorf("%s = %q, %v", uri, id, ok)
		}
	}
}

func TestShuffledTracksReachTheEndOfALongPlaylist(t *testing.T) {
	session, _ := longPlaylist(t, 120)
	tracks, err := session.ShuffledTracks(t.Context(), "mix")
	seen := map[string]bool{}
	for _, track := range tracks {
		seen[track.ID] = true
	}
	inOrder := slices.IsSortedFunc(tracks, func(a, b Track) int { return place(a) - place(b) })
	if err != nil || len(tracks) != 120 || len(seen) != 120 || inOrder {
		t.Errorf("%d tracks, %d different ones, in order: %v, %v", len(tracks), len(seen), inOrder, err)
	}

	session, requests := longPlaylist(t, 5000)
	tracks, err = session.ShuffledTracks(t.Context(), "mix")
	beyond := slices.ContainsFunc(tracks, func(track Track) bool { return place(track) >= maxContextPages*pageSize })
	if got := requests.Load(); err != nil || len(tracks) != maxContextPages*pageSize || got != maxContextPages || !beyond {
		t.Errorf("%d tracks after %d requests, some from the end: %v, %v", len(tracks), got, beyond, err)
	}
}

func TestLikedSongsComeInPages(t *testing.T) {
	session, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != "/me/tracks?limit=50&offset=50" {
			t.Errorf("url = %s", r.URL)
		}
		_, _ = io.WriteString(w, `{"total":180,"next":"more","items":[{"track":{"id":"1","uri":"spotify:track:1","type":"track","name":"One","duration_ms":1000,
			"album":{"images":[{"url":"640","width":640},{"url":"300","width":300},{"url":"64","width":64}]}}}]}`)
	})
	page, err := session.PlaylistPage(t.Context(), LikedSongs, 50)
	if err != nil || page.Total != 180 || page.Next != 100 || len(page.Tracks) != 1 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	if track := page.Tracks[0]; track.ImageURL != "300" || track.CoverURL != "640" {
		t.Errorf("pictures = %s, %s", track.ImageURL, track.CoverURL)
	}
}

func TestExpiredRefreshTokenAsksForLogin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"Refresh token expired"}`)
	}))
	defer server.Close()
	if _, err := NewClient(Config{AccountsURL: server.URL}).Refresh(t.Context(), "old"); !errors.Is(err, ErrLoginExpired) {
		t.Errorf("error = %v", err)
	}
}
