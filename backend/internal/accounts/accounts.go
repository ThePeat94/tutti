// Package accounts keeps the Spotify access of every user alive.
package accounts

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
	"github.com/ThePeat94/spotify-sync/internal/store"
)

const renewBeforeExpiry = time.Minute

type Accounts struct {
	store   *store.Store
	spotify *spotify.Client

	mu     sync.Mutex
	tokens map[string]*tokens
}

func New(db *store.Store, client *spotify.Client) *Accounts {
	return &Accounts{store: db, spotify: client, tokens: map[string]*tokens{}}
}

func (a *Accounts) LoginURL(state string) string { return a.spotify.LoginURL(state) }

// Login finishes the login that LoginURL started.
func (a *Accounts) Login(ctx context.Context, code string) (store.User, error) {
	token, err := a.spotify.ExchangeCode(ctx, code)
	if err != nil {
		return store.User{}, err
	}
	profile, err := a.spotify.Session(fixedToken(token.Access)).Me(ctx)
	if err != nil {
		return store.User{}, err
	}
	user, err := a.store.SaveLogin(ctx, store.User{SpotifyID: profile.ID, Name: profile.Name, ImageURL: profile.ImageURL, Scopes: token.Scopes}, token.Refresh)
	if err != nil {
		return store.User{}, err
	}

	current := a.tokensOf(user.ID)
	current.mu.Lock()
	defer current.mu.Unlock()
	current.token = token
	return user, nil
}

// Spotify returns the API access of a user.
func (a *Accounts) Spotify(userID string) *spotify.Session {
	return a.spotify.Session(a.tokensOf(userID))
}

func (a *Accounts) tokensOf(userID string) *tokens {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tokens[userID] == nil {
		a.tokens[userID] = &tokens{accounts: a, userID: userID}
	}
	return a.tokens[userID]
}

type tokens struct {
	accounts *Accounts
	userID   string

	mu    sync.Mutex // also keeps two requests from refreshing at the same time
	token spotify.Token
}

func (t *tokens) AccessToken(ctx context.Context, renew bool) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !renew && time.Until(t.token.ExpiresAt) > renewBeforeExpiry {
		return t.token.Access, nil
	}

	refreshToken, err := t.accounts.store.RefreshToken(ctx, t.userID)
	if errors.Is(err, store.ErrUnreadableToken) {
		return "", spotify.ErrLoginExpired // a new login replaces the token
	}
	if err != nil {
		return "", err
	}
	token, err := t.accounts.spotify.Refresh(ctx, refreshToken)
	if err != nil {
		return "", err
	}
	if token.Refresh != "" && token.Refresh != refreshToken {
		if err := t.accounts.store.SaveRefreshToken(ctx, t.userID, token.Refresh); err != nil {
			return "", err
		}
	}
	t.token = token
	return token.Access, nil
}

type fixedToken string

func (t fixedToken) AccessToken(_ context.Context, renew bool) (string, error) {
	if renew {
		return "", errors.New("Spotify rejected a fresh access token")
	}
	return string(t), nil
}
