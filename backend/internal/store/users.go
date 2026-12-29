package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type User struct {
	ID        string
	SpotifyID string
	Name      string
	ImageURL  string
	Scopes    string // what the last login allows Tutti to do
}

// SaveLogin creates the user or updates what Spotify reports about them.
func (s *Store) SaveLogin(ctx context.Context, user User, refreshToken string) (User, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (id, spotify_id, name, image_url, scopes, refresh_token)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (spotify_id) DO UPDATE
		SET name = excluded.name, image_url = excluded.image_url, scopes = excluded.scopes,
		    refresh_token = excluded.refresh_token
		RETURNING id`,
		rand.Text(), user.SpotifyID, user.Name, user.ImageURL, user.Scopes, s.sealer.seal(refreshToken, user.SpotifyID),
	).Scan(&user.ID)
	return user, err
}

func (s *Store) RefreshToken(ctx context.Context, userID string) (string, error) {
	var spotifyID string
	var sealed []byte
	err := s.pool.QueryRow(ctx, `SELECT spotify_id, refresh_token FROM users WHERE id = $1`, userID).Scan(&spotifyID, &sealed)
	if err != nil {
		return "", notFound(err)
	}
	return s.sealer.open(sealed, spotifyID)
}

func (s *Store) SaveRefreshToken(ctx context.Context, userID, refreshToken string) error {
	var spotifyID string
	if err := s.pool.QueryRow(ctx, `SELECT spotify_id FROM users WHERE id = $1`, userID).Scan(&spotifyID); err != nil {
		return notFound(err)
	}
	_, err := s.pool.Exec(ctx, `UPDATE users SET refresh_token = $2 WHERE id = $1`, userID, s.sealer.seal(refreshToken, spotifyID))
	return err
}

// CreateSession returns the secret for the cookie. The database only knows its hash.
func (s *Store) CreateSession(ctx context.Context, userID string, lifetime time.Duration) (string, error) {
	token := rand.Text()
	_, err := s.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash(token), userID, time.Now().Add(lifetime))
	return token, err
}

func (s *Store) UserBySession(ctx context.Context, token string) (User, error) {
	var user User
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.spotify_id, u.name, u.image_url, u.scopes
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, hash(token),
	).Scan(&user.ID, &user.SpotifyID, &user.Name, &user.ImageURL, &user.Scopes)
	return user, notFound(err)
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash(token))
	return err
}

func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
