package httpapi

import (
	"bufio"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// waitFor reads live updates until one of them matches.
func (v *visitor) waitFor(code string, matches func(roomBody) bool) roomBody {
	v.Helper()
	response, err := v.client.Get(v.url + "/api/rooms/" + code + "/events")
	if err != nil {
		v.Fatal(err)
	}
	defer response.Body.Close()
	lines := bufio.NewScanner(response.Body)
	lines.Buffer(nil, 1<<20)
	var body roomBody // keeps the queue when an update comes without it
	for lines.Scan() {
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
			if err := json.Unmarshal([]byte(data), &body); err != nil {
				v.Fatal(err)
			}
			if matches(body) {
				return body
			}
		}
	}
	v.Fatalf("no matching update: %v", lines.Err())
	return roomBody{}
}

func TestTwoPeopleListenTogether(t *testing.T) {
	a := startApp(t)
	ada, ben := a.login("ada"), a.login("ben")
	code := ada.send("POST", "/api/rooms", nil, http.StatusCreated)["code"].(string)
	room := "/api/rooms/" + code

	ben.send("POST", room+"/play", nil, http.StatusForbidden)
	ben.send("POST", room+"/join", nil, http.StatusNoContent)
	if added := ben.send("POST", room+"/queue", map[string]any{"playlistId": "friday"}, http.StatusOK)["added"]; added != 8.0 {
		t.Errorf("added %v songs", added)
	}
	ada.send("POST", room+"/play", nil, http.StatusNoContent)

	body := ada.waitFor(code, func(body roomBody) bool {
		for _, listener := range body.Listeners {
			if listener.Status != "in_sync" {
				return false
			}
		}
		return len(body.Listeners) == 2
	})
	if !body.Playing || body.Queue[0].Title != "Night Bus Home" {
		t.Errorf("room = %+v", body)
	}

	ben.send("POST", room+"/leave", nil, http.StatusNoContent)
	if me := ben.send("GET", "/api/me", nil, http.StatusOK); me["name"] != "Ben" || me["room"] != "" {
		t.Errorf("me = %v", me)
	}
}

func TestQueueCanBeChanged(t *testing.T) {
	a := startApp(t)
	ada := a.login("ada")
	code := ada.send("POST", "/api/rooms", nil, http.StatusCreated)["code"].(string)
	room := "/api/rooms/" + code
	ada.send("POST", room+"/queue", map[string]any{"trackIds": []string{"demo1", "demo2", "demo3"}}, http.StatusOK)
	ada.send("POST", room+"/queue", map[string]any{}, http.StatusBadRequest)

	titles := func() string {
		body := ada.waitFor(code, func(roomBody) bool { return true })
		var ids []string
		for _, item := range body.Queue {
			ids = append(ids, item.ID)
		}
		return strings.Join(ids, " ")
	}
	queue := ada.waitFor(code, func(roomBody) bool { return true }).Queue
	ada.send("POST", room+"/queue/"+queue[2].ItemID+"/move", map[string]int{"position": 0}, http.StatusNoContent)
	if got := titles(); got != "demo1 demo3 demo2" {
		t.Errorf("queue = %s", got)
	}
	ada.send("DELETE", room+"/queue/"+queue[1].ItemID, nil, http.StatusNoContent)
	ada.send("DELETE", room+"/queue/"+queue[1].ItemID, nil, http.StatusConflict)

	ben := a.login("ben")
	ben.send("POST", room+"/join", nil, http.StatusNoContent)
	ben.send("DELETE", room+"/queue/"+queue[2].ItemID, nil, http.StatusConflict)
	ben.send("DELETE", room+"/queue", nil, http.StatusNoContent)
	ada.send("POST", room+"/skip", map[string]string{"itemId": queue[0].ItemID}, http.StatusNoContent)
	if got := titles(); got != "demo3" {
		t.Errorf("queue = %s", got)
	}
	ada.send("POST", room+"/queue", map[string]any{"trackIds": []string{"demo1", "demo2"}}, http.StatusOK)
	ada.send("DELETE", room+"/queue", nil, http.StatusNoContent)
	if got := titles(); got != "demo3" {
		t.Errorf("after clearing the queue = %s", got)
	}
}

func TestPlaylistsCanBeShuffled(t *testing.T) {
	a := startApp(t)
	ada := a.login("ada")
	code := ada.send("POST", "/api/rooms", nil, http.StatusCreated)["code"].(string)
	room := "/api/rooms/" + code
	songs := func() (ids []string) {
		for _, item := range ada.waitFor(code, func(roomBody) bool { return true }).Queue {
			ids = append(ids, item.ID)
		}
		return ids
	}
	ada.send("POST", room+"/queue", map[string]any{"playlistId": "friday"}, http.StatusOK)
	inOrder := songs()

	// Eight songs may land in the same order by chance, but not again and again.
	mixed := func(change func()) bool {
		for range 5 {
			before := songs()
			change()
			if after := songs(); !slices.Equal(after[len(after)-len(inOrder):], before[len(before)-len(inOrder):]) {
				return true
			}
		}
		return false
	}
	if !mixed(func() { ada.send("POST", room+"/queue/shuffle", nil, http.StatusNoContent) }) {
		t.Error("the queue was not shuffled")
	}
	if !mixed(func() {
		ada.send("POST", room+"/queue", map[string]any{"playlistId": "friday", "shuffle": true}, http.StatusOK)
	}) {
		t.Error("the playlist was not shuffled")
	}
}

func TestSongsAndPlaylistsStartAtOnce(t *testing.T) {
	a := startApp(t)
	ada := a.login("ada")
	code := ada.send("POST", "/api/rooms", nil, http.StatusCreated)["code"].(string)
	room := "/api/rooms/" + code
	want := func(songs string) (queue []itemBody) {
		t.Helper()
		body := ada.waitFor(code, func(roomBody) bool { return true })
		var ids []string
		for _, item := range body.Queue {
			ids = append(ids, strings.TrimPrefix(item.ID, "demo"))
		}
		if got := strings.Join(ids, " "); got != songs || !body.Playing {
			t.Errorf("queue = %s, playing = %v, want %s", got, body.Playing, songs)
		}
		return body.Queue
	}
	ada.send("POST", room+"/queue", map[string]any{"trackIds": []string{"demo16"}, "play": true}, http.StatusOK)
	want("16")
	ada.send("POST", room+"/queue", map[string]any{"playlistId": "friday", "play": true}, http.StatusOK)
	want("1 2 3 4 5 6 7 8")
	ada.send("POST", room+"/queue", map[string]any{"playlistId": "friday", "startId": "demo6", "play": true}, http.StatusOK)
	queue := want("6 7 8")
	ada.send("POST", room+"/queue/"+queue[2].ItemID+"/play", nil, http.StatusNoContent)
	want("8 7")
	ada.send("POST", room+"/queue/"+queue[2].ItemID+"/play", nil, http.StatusConflict)

	ada.send("POST", room+"/queue", map[string]any{"playlistId": "friday", "startId": "demo3", "shuffle": true, "play": true}, http.StatusOK)
	queue = ada.waitFor(code, func(roomBody) bool { return true }).Queue
	if len(queue) != 8 || queue[0].ID != "demo3" {
		t.Errorf("%d songs begin with %s", len(queue), queue[0].ID)
	}
	ada.send("POST", room+"/queue", map[string]any{"playlistId": "unknown", "play": true}, http.StatusNotFound)
}

func TestUpdatesOnlyRepeatAChangedQueue(t *testing.T) {
	ada := startApp(t).login("ada")
	code := ada.send("POST", "/api/rooms", nil, http.StatusCreated)["code"].(string)
	room := "/api/rooms/" + code
	ada.send("POST", room+"/queue", map[string]any{"trackIds": []string{"demo1"}}, http.StatusOK)
	response, err := ada.client.Get(ada.url + room + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	lines := bufio.NewScanner(response.Body)
	next := func(matches func(update map[string]any) bool) map[string]any {
		for lines.Scan() {
			var update map[string]any
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok && json.Unmarshal([]byte(data), &update) == nil && matches(update) {
				return update
			}
		}
		t.Fatalf("no matching update: %v", lines.Err())
		return nil
	}
	if first := next(func(map[string]any) bool { return true }); len(first["queue"].([]any)) != 1 {
		t.Errorf("first update = %v", first)
	}
	ada.send("POST", room+"/play", nil, http.StatusNoContent)
	if playing := next(func(update map[string]any) bool { return update["playing"] == true }); playing["queue"] != nil {
		t.Errorf("the queue came again: %v", playing)
	}
	ada.send("POST", room+"/queue", map[string]any{"trackIds": []string{"demo2"}}, http.StatusOK)
	next(func(update map[string]any) bool {
		queue, _ := update["queue"].([]any)
		return len(queue) == 2
	})
}
