package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/room"
	"github.com/ThePeat94/spotify-sync/internal/spotify"
	"github.com/ThePeat94/spotify-sync/internal/store"
)

const (
	heartbeat       = 20 * time.Second
	maxTracksPerAdd = 20
)

type roomHandler func(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room)

// inRoom lets only the people in a room see and change it.
func (s *server) inRoom(next roomHandler) http.HandlerFunc {
	return s.signedIn(func(w http.ResponseWriter, r *http.Request, user store.User) {
		current, ok := s.Rooms.RoomOf(user.ID)
		if !ok || current.Code != r.PathValue("code") {
			writeError(w, http.StatusForbidden, "not_in_room", "Join the room first.")
			return
		}
		next(w, r, user, current)
	})
}

type roomBody struct {
	Code       string         `json:"code"`
	ServerTime int64          `json:"serverTime"`
	Playing    bool           `json:"playing"`
	PositionMs int64          `json:"positionMs"`
	Queue      []itemBody     `json:"queue,omitzero"` // missing if it is the same as before
	Listeners  []listenerBody `json:"listeners"`
}

type itemBody struct {
	ItemID  string `json:"itemId"`
	AddedBy string `json:"addedBy"`
	// FromSpotify marks songs that the person has queued in their Spotify app.
	FromSpotify bool `json:"fromSpotify"`
	trackBody
}

type listenerBody struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	ImageURL string      `json:"imageUrl"`
	Status   room.Status `json:"status"`
	DriftMs  int64       `json:"driftMs"`
	Device   string      `json:"device"`
}

func toRoomBody(snapshot room.Snapshot) roomBody {
	body := roomBody{
		Code:       snapshot.Code,
		ServerTime: snapshot.At.UnixMilli(),
		Playing:    snapshot.Playing,
		PositionMs: snapshot.Position.Milliseconds(),
		Queue:      make([]itemBody, len(snapshot.Queue)),
		Listeners:  make([]listenerBody, len(snapshot.Listeners)),
	}
	for i, item := range snapshot.Queue {
		body.Queue[i] = itemBody{ItemID: item.ID, AddedBy: item.AddedBy, FromSpotify: item.FromSpotify, trackBody: toTrackBody(item.Track)}
	}
	for i, l := range snapshot.Listeners {
		body.Listeners[i] = listenerBody{ID: l.ID, Name: l.Name, ImageURL: l.ImageURL, Status: l.Status, DriftMs: l.Drift.Milliseconds(), Device: l.Device}
	}
	return body
}

func person(user store.User) room.Person {
	return room.Person{ID: user.ID, Name: user.Name, ImageURL: user.ImageURL}
}

func (s *server) createRoom(w http.ResponseWriter, r *http.Request, user store.User) {
	created, err := s.Rooms.Create(r.Context(), person(user))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"code": created.Code})
}

func (s *server) joinRoom(w http.ResponseWriter, r *http.Request, user store.User) {
	_, err := s.Rooms.Join(r.Context(), person(user), r.PathValue("code"))
	s.done(w, err)
}

func (s *server) leaveRoom(w http.ResponseWriter, r *http.Request, user store.User, _ *room.Room) {
	s.done(w, s.Rooms.Leave(r.Context(), user.ID))
}

func (s *server) done(w http.ResponseWriter, err error) {
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// roomEvents sends the room after every change, starting with everything a
// reconnected browser needs. The queue only follows again when it has changed,
// because it is large and phones pay for it.
func (s *server) roomEvents(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	changes, stop := current.Watch()
	defer stop()
	current.Opened(user.ID)
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Accel-Buffering", "no") // nginx would hold the events back
	stream := http.NewResponseController(w)

	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	var queue []room.Item
	for first := true; ; first = false {
		if now, ok := s.Rooms.RoomOf(user.ID); !ok || now != current {
			_, _ = fmt.Fprint(w, "event: left\ndata: {}\n\n")
			_ = stream.Flush()
			return
		}
		snapshot := current.Snapshot()
		body := toRoomBody(snapshot)
		if !first && slices.Equal(queue, snapshot.Queue) {
			body.Queue = nil
		}
		queue = snapshot.Queue
		encoded, err := json.Marshal(body)
		if err != nil {
			s.Log.Error("could not encode room", "error", err)
			return
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", encoded); err != nil {
			return
		}
		if err := stream.Flush(); err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.Closing.Done():
			return
		case <-changes:
		case <-ticker.C:
		}
	}
}

func (s *server) play(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	s.done(w, current.Play(r.Context(), user.ID))
}

func (s *server) pause(w http.ResponseWriter, r *http.Request, _ store.User, current *room.Room) {
	s.done(w, current.Pause(r.Context()))
}

func (s *server) skip(w http.ResponseWriter, r *http.Request, _ store.User, current *room.Room) {
	if body, ok := readJSON[struct {
		ItemID string `json:"itemId"`
	}](w, r); ok {
		s.done(w, current.Skip(r.Context(), body.ItemID))
	}
}

func (s *server) seek(w http.ResponseWriter, r *http.Request, _ store.User, current *room.Room) {
	if body, ok := readJSON[struct {
		ItemID     string `json:"itemId"`
		PositionMs int64  `json:"positionMs"`
	}](w, r); ok {
		s.done(w, current.Seek(r.Context(), body.ItemID, time.Duration(body.PositionMs)*time.Millisecond))
	}
}

func (s *server) rejoin(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	if body, ok := readJSON[struct {
		DeviceID string `json:"deviceId"`
	}](w, r); ok {
		current.Rejoin(user.ID, body.DeviceID)
		w.WriteHeader(http.StatusNoContent)
	}
}

type songsBody struct {
	TrackIDs   []string `json:"trackIds"`
	PlaylistID string   `json:"playlistId"`
	Shuffle    bool     `json:"shuffle"`
	// StartID is the song of the playlist that comes first. Offset is the page
	// where it was seen.
	StartID string `json:"startId"`
	Offset  int    `json:"offset"`
	// Play replaces the current song instead of waiting for a turn.
	Play bool `json:"play"`
}

func (s *server) addToQueue(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	body, ok := readJSON[songsBody](w, r)
	if !ok {
		return
	}
	if len(body.TrackIDs) > maxTracksPerAdd || (len(body.TrackIDs) == 0) == (body.PlaylistID == "") {
		writeError(w, http.StatusBadRequest, "invalid_request", "Add either songs or one playlist.")
		return
	}
	session := s.Accounts.Spotify(user.ID)
	source, load, fail := room.Picked, s.loadSongs, s.fail
	if body.PlaylistID != "" {
		source, load, fail = room.FromPlaylist, s.loadPlaylist, s.failPlaylist
	}
	tracks, err := load(r.Context(), session, body)
	if err != nil {
		fail(w, err)
		return
	}
	if len(tracks) == 0 {
		writeError(w, http.StatusConflict, "no_songs", "Spotify has no songs for other apps in this playlist.")
		return
	}
	change := current.Add
	if body.Play {
		change = current.PlayNow
	}
	added, err := change(r.Context(), user.ID, tracks, source)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"added": added})
}

func (s *server) loadPlaylist(ctx context.Context, session *spotify.Session, body songsBody) ([]spotify.Track, error) {
	if !body.Shuffle {
		return session.PlaylistTracks(ctx, body.PlaylistID, max(0, body.Offset), body.StartID, room.MaxSongs)
	}
	tracks, err := session.ShuffledTracks(ctx, body.PlaylistID)
	if err != nil || body.StartID == "" {
		return tracks, err
	}
	start, err := s.loadTrack(ctx, session, body.StartID)
	others := slices.DeleteFunc(tracks, func(track spotify.Track) bool { return track.ID == body.StartID })
	return append([]spotify.Track{start}, others...), err
}

func (s *server) loadSongs(ctx context.Context, session *spotify.Session, body songsBody) (tracks []spotify.Track, err error) {
	for _, id := range body.TrackIDs {
		track, err := s.loadTrack(ctx, session, id)
		if err != nil {
			return nil, err
		}
		tracks = append(tracks, track)
	}
	return tracks, nil
}

func (s *server) loadTrack(ctx context.Context, session *spotify.Session, id string) (spotify.Track, error) {
	if track, ok := s.seen.get(id); ok {
		return track, nil
	}
	return session.Track(ctx, id)
}

func (s *server) jump(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	s.done(w, current.Jump(r.Context(), user.ID, r.PathValue("item")))
}

func (s *server) clearQueue(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	s.done(w, current.Clear(r.Context(), user.ID))
}

func (s *server) removeFromQueue(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	s.done(w, current.Remove(r.Context(), user.ID, r.PathValue("item")))
}

func (s *server) shuffle(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	s.done(w, current.Shuffle(r.Context(), user.ID))
}

func (s *server) moveInQueue(w http.ResponseWriter, r *http.Request, user store.User, current *room.Room) {
	if body, ok := readJSON[struct {
		Position int `json:"position"`
	}](w, r); ok {
		s.done(w, current.Move(r.Context(), user.ID, r.PathValue("item"), body.Position))
	}
}
