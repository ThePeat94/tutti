// Package spotify talks to the parts of the Spotify Web API that Tutti needs.
package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	requestTimeout    = 10 * time.Second
	defaultRetryAfter = 5 * time.Second
	quotaRetryAfter   = 15 * time.Minute
	maxResponseBytes  = 4 << 20
)

var (
	ErrLoginExpired    = errors.New("the Spotify login has expired")
	ErrNotAllowed      = errors.New("the account is not on the allowlist of the Spotify app")
	ErrPremiumRequired = errors.New("the account has no Spotify Premium")
	ErrNoDevice        = errors.New("no Spotify app is open")
)

// RateLimitError means that Spotify wants no requests before Until. Besides the
// limit for short bursts, all apps of a developer share a quota.
type RateLimitError struct {
	Until time.Time
	Quota bool
}

func (e *RateLimitError) Error() string {
	return "Spotify rate limit reached until " + e.Until.Format(time.TimeOnly)
}

type APIError struct {
	Status  int
	Message string
	Reason  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Spotify answered %d: %s", e.Status, e.Message)
}

type Config struct {
	ClientID     string
	ClientSecret string
	AccountsURL  string
	APIURL       string
	RedirectURL  string
}

type Client struct {
	cfg  Config
	http *http.Client

	mu    sync.Mutex
	limit *RateLimitError
}

func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{Timeout: requestTimeout}}
}

// TokenSource supplies the access token of one user. With renew it must not
// return the previous token again.
type TokenSource interface {
	AccessToken(ctx context.Context, renew bool) (string, error)
}

// Session sends requests in the name of one user.
type Session struct {
	client *Client
	tokens TokenSource
}

func (c *Client) Session(tokens TokenSource) *Session {
	return &Session{client: c, tokens: tokens}
}

func (s *Session) call(ctx context.Context, method, path string, query url.Values, body, result any) error {
	token, err := s.tokens.AccessToken(ctx, false)
	if err != nil {
		return err
	}
	err = s.client.request(ctx, token, method, path, query, body, result)

	var apiError *APIError
	if errors.As(err, &apiError) && apiError.Status == http.StatusUnauthorized {
		if token, err = s.tokens.AccessToken(ctx, true); err != nil {
			return err
		}
		err = s.client.request(ctx, token, method, path, query, body, result)
	}
	return err
}

func (c *Client) request(ctx context.Context, token, method, path string, query url.Values, body, result any) error {
	if err := c.blocked(); err != nil {
		return err
	}

	address := strings.TrimRight(c.cfg.APIURL, "/") + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, address, payload)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return err
	}

	if response.StatusCode == http.StatusTooManyRequests {
		return c.block(response.Header.Get("Retry-After"), content)
	}
	if response.StatusCode >= 300 {
		return apiError(response.StatusCode, content)
	}
	// Player commands may answer with a body that is not JSON.
	if result == nil || response.StatusCode == http.StatusNoContent || len(content) == 0 {
		return nil
	}
	return json.Unmarshal(content, result)
}

// All users share the limit of the app, so one refused request stops everyone.
func (c *Client) block(retryAfter string, content []byte) error {
	limit := &RateLimitError{Quota: bytes.Contains(content, []byte("QUOTA_EXCEEDED"))}
	wait := defaultRetryAfter
	if limit.Quota {
		wait = quotaRetryAfter
	}
	if seconds, err := strconv.Atoi(retryAfter); err == nil && seconds > 0 {
		wait = time.Duration(seconds) * time.Second
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	limit.Until = time.Now().Add(wait)
	c.limit = limit
	return limit
}

func (c *Client) blocked() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limit != nil && time.Now().Before(c.limit.Until) {
		return c.limit
	}
	return nil
}

func apiError(status int, content []byte) error {
	var body struct {
		Error struct {
			Message string `json:"message"`
			Reason  string `json:"reason"`
		} `json:"error"`
	}
	if json.Unmarshal(content, &body) != nil {
		// Spotify explains a missing allowlist entry in plain text.
		body.Error.Message = strings.TrimSpace(string(content[:min(len(content), 200)]))
	}
	result := &APIError{Status: status, Message: body.Error.Message, Reason: body.Error.Reason}

	switch {
	case result.Reason == "NO_ACTIVE_DEVICE", status == http.StatusNotFound && strings.Contains(strings.ToLower(result.Message), "device"):
		return errors.Join(ErrNoDevice, result)
	case result.Reason == "PREMIUM_REQUIRED":
		return errors.Join(ErrPremiumRequired, result)
	case status == http.StatusForbidden && strings.Contains(strings.ToLower(result.Message), "not registered"),
		status == http.StatusForbidden && strings.Contains(strings.ToLower(result.Message), "may not be registered"):
		return errors.Join(ErrNotAllowed, result)
	}
	return result
}
