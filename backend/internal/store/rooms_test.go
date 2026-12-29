package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/room"
	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

func TestRoomsComeBackAsTheyWereSaved(t *testing.T) {
	s, ctx := OpenTest(t), t.Context()
	user, err := s.SaveLogin(ctx, User{SpotifyID: "ada", Name: "Ada"}, "token")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"FIRST", "SECOND"} {
		if err := s.CreateRoom(ctx, code); err != nil {
			t.Fatal(err)
		}
		// Joining the second room leaves the first one.
		if err := s.SaveMember(ctx, user.ID, code); err != nil {
			t.Fatal(err)
		}
	}
	state := room.State{
		Playing: true, Position: 1500 * time.Millisecond, Since: time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC),
		Queue: []room.Item{{ID: "1", AddedBy: user.ID, Track: spotify.Track{ID: "t", URI: "spotify:track:t", Title: "Song", Duration: 3 * time.Minute}}},
	}
	if err := s.SaveRoom(ctx, "SECOND", state); err != nil {
		t.Fatal(err)
	}

	rooms, err := s.Rooms(ctx)
	if err != nil || len(rooms) != 2 {
		t.Fatalf("rooms = %+v, %v", rooms, err)
	}
	if len(rooms[0].Members) != 0 || len(rooms[1].Members) != 1 || rooms[1].Members[0].Name != "Ada" {
		t.Errorf("members = %+v, %+v", rooms[0].Members, rooms[1].Members)
	}
	got := rooms[1].State
	got.Since = got.Since.UTC()
	if !reflect.DeepEqual(got, state) {
		t.Errorf("state = %+v, want %+v", got, state)
	}
}

func TestIdleRoomsAreDeleted(t *testing.T) {
	s, ctx := OpenTest(t), t.Context()
	if err := s.CreateRoom(ctx, "OLD"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteIdleRooms(ctx, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if rooms, _ := s.Rooms(ctx); len(rooms) != 1 {
		t.Error("a recent room was deleted")
	}
	if err := s.DeleteIdleRooms(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if rooms, _ := s.Rooms(ctx); len(rooms) != 0 {
		t.Error("an idle room is still there")
	}
}

func TestTheStateOfAListenerIsKept(t *testing.T) {
	db := OpenTest(t)
	user, err := db.SaveLogin(t.Context(), User{SpotifyID: "ada", Name: "Ada"}, "token")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := db.Listener(t.Context(), user.ID); err != nil || string(got) != "{}" {
		t.Errorf("at first: %s, %v", got, err)
	}
	const want = `{"away": "paused"}`
	if err := db.SaveListener(t.Context(), user.ID, []byte(want)); err != nil {
		t.Fatal(err)
	}
	if got, err := db.Listener(t.Context(), user.ID); err != nil || string(got) != want {
		t.Errorf("after saving: %s, %v", got, err)
	}
}
