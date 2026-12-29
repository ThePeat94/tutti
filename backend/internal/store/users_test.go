package store

import (
	"errors"
	"testing"
	"time"
)

func TestLoginKeepsTheSameUser(t *testing.T) {
	s, ctx := OpenTest(t), t.Context()
	first, err := s.SaveLogin(ctx, User{SpotifyID: "ada", Name: "Ada"}, "token-1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.SaveLogin(ctx, User{SpotifyID: "ada", Name: "Ada L."}, "token-2")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Errorf("second login created a new user")
	}
	if token, err := s.RefreshToken(ctx, first.ID); err != nil || token != "token-2" {
		t.Errorf("refresh token = %q, %v", token, err)
	}
}

func TestRefreshTokensAreEncrypted(t *testing.T) {
	s, ctx := OpenTest(t), t.Context()
	user, err := s.SaveLogin(ctx, User{SpotifyID: "ada", Name: "Ada"}, "very-secret-token")
	if err != nil {
		t.Fatal(err)
	}
	var readable bool
	err = s.pool.QueryRow(ctx, `SELECT position('very-secret-token'::bytea IN refresh_token) > 0 FROM users`).Scan(&readable)
	if err != nil || readable {
		t.Errorf("readable = %v, %v", readable, err)
	}

	s.sealer, err = newSealer("another secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RefreshToken(ctx, user.ID); !errors.Is(err, ErrUnreadableToken) {
		t.Errorf("with another APP_SECRET: %v", err)
	}
}

func TestSessionsExpireAndEnd(t *testing.T) {
	s, ctx := OpenTest(t), t.Context()
	user, err := s.SaveLogin(ctx, User{SpotifyID: "ada", Name: "Ada"}, "token")
	if err != nil {
		t.Fatal(err)
	}
	valid, err := s.CreateSession(ctx, user.ID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	expired, err := s.CreateSession(ctx, user.ID, -time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	if found, err := s.UserBySession(ctx, valid); err != nil || found != user {
		t.Errorf("user = %+v, %v", found, err)
	}
	if _, err := s.UserBySession(ctx, expired); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session: %v", err)
	}
	if err := s.DeleteSession(ctx, valid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(ctx, valid); !errors.Is(err, ErrNotFound) {
		t.Errorf("ended session: %v", err)
	}
}
