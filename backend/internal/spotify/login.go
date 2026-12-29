package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

var scopes = []string{
	"user-read-playback-state",
	"user-read-currently-playing",
	"user-modify-playback-state",
	"user-library-read",
	"playlist-read-private",
	"playlist-read-collaborative",
}

// Covers tells whether a login allows everything that this version needs.
func Covers(granted string) bool {
	fields := strings.Fields(granted)
	for _, scope := range scopes {
		if !slices.Contains(fields, scope) {
			return false
		}
	}
	return true
}

type Token struct {
	Access    string
	Refresh   string // empty if Spotify keeps the previous one
	Scopes    string
	ExpiresAt time.Time
}

func (c *Client) LoginURL(state string) string {
	return c.cfg.AccountsURL + "/authorize?" + url.Values{
		"response_type": {"code"},
		"client_id":     {c.cfg.ClientID},
		"redirect_uri":  {c.cfg.RedirectURL},
		"scope":         {strings.Join(scopes, " ")},
		"state":         {state},
	}.Encode()
}

func (c *Client) ExchangeCode(ctx context.Context, code string) (Token, error) {
	return c.token(ctx, url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {c.cfg.RedirectURL},
	})
}

func (c *Client) Refresh(ctx context.Context, refreshToken string) (Token, error) {
	return c.token(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
}

func (c *Client) token(ctx context.Context, form url.Values) (Token, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.AccountsURL+"/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	response, err := c.http.Do(request)
	if err != nil {
		return Token{}, err
	}
	defer response.Body.Close()

	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		Scope        string `json:"scope"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponseBytes)).Decode(&body); err != nil {
		return Token{}, fmt.Errorf("read token response (%s): %w", response.Status, err)
	}
	if body.Error == "invalid_grant" {
		return Token{}, ErrLoginExpired
	}
	if response.StatusCode != http.StatusOK || body.AccessToken == "" {
		return Token{}, fmt.Errorf("Spotify login answered %s: %s %s", response.Status, body.Error, body.Description)
	}
	return Token{
		Access:    body.AccessToken,
		Refresh:   body.RefreshToken,
		Scopes:    body.Scope,
		ExpiresAt: time.Now().Add(time.Duration(body.ExpiresIn) * time.Second),
	}, nil
}
