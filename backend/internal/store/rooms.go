package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ThePeat94/spotify-sync/internal/room"
)

func (s *Store) CreateRoom(ctx context.Context, code string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO rooms (code) VALUES ($1)`, code)
	return err
}

func (s *Store) SaveRoom(ctx context.Context, code string, state room.State) error {
	queue := state.Queue
	if queue == nil {
		queue = []room.Item{}
	}
	encoded, err := json.Marshal(queue)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE rooms SET playing = $2, position_ms = $3, since = $4, queue = $5, updated_at = now()
		WHERE code = $1`,
		code, state.Playing, state.Position.Milliseconds(), state.Since, encoded)
	return err
}

func (s *Store) Rooms(ctx context.Context) ([]room.Stored, error) {
	rows, err := s.pool.Query(ctx, `SELECT code, playing, position_ms, since, queue FROM rooms ORDER BY code`)
	if err != nil {
		return nil, err
	}
	rooms, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (room.Stored, error) {
		var stored room.Stored
		var positionMs int64
		var queue []byte
		if err := row.Scan(&stored.Code, &stored.State.Playing, &positionMs, &stored.State.Since, &queue); err != nil {
			return stored, err
		}
		stored.State.Position = time.Duration(positionMs) * time.Millisecond
		return stored, json.Unmarshal(queue, &stored.State.Queue)
	})
	if err != nil {
		return nil, err
	}

	members, err := s.members(ctx)
	if err != nil {
		return nil, err
	}
	for i := range rooms {
		rooms[i].Members = members[rooms[i].Code]
	}
	return rooms, nil
}

func (s *Store) members(ctx context.Context) (map[string][]room.Person, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.room_code, u.id, u.name, u.image_url
		FROM members m JOIN users u ON u.id = m.user_id
		ORDER BY m.joined_at`)
	if err != nil {
		return nil, err
	}
	members := map[string][]room.Person{}
	var code string
	var person room.Person
	_, err = pgx.ForEachRow(rows, []any{&code, &person.ID, &person.Name, &person.ImageURL}, func() error {
		members[code] = append(members[code], person)
		return nil
	})
	return members, err
}

func (s *Store) SaveQueued(ctx context.Context, personID string, uris []string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET spotify_queue = $2 WHERE id = $1`, personID, append([]string{}, uris...))
	return err
}

func (s *Store) Queued(ctx context.Context, personID string) (uris []string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT spotify_queue FROM users WHERE id = $1`, personID).Scan(&uris)
	return uris, notFound(err)
}

func (s *Store) DeleteIdleRooms(ctx context.Context, before time.Time) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM rooms WHERE updated_at < $1`, before)
	return err
}

func (s *Store) SaveMember(ctx context.Context, personID, code string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO members (user_id, room_code) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET room_code = excluded.room_code, joined_at = now()`, personID, code)
	return err
}

func (s *Store) DeleteMember(ctx context.Context, personID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM members WHERE user_id = $1`, personID)
	return err
}
