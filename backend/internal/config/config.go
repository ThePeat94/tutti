// Package config reads the settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const minSecretLength = 32

type Config struct {
	ListenAddr  string
	PublicURL   *url.URL
	DatabaseURL string
	AppSecret   string
	StaticDir   string
	Spotify     Spotify
}

type Spotify struct {
	ClientID     string
	ClientSecret string
	AccountsURL  string
	APIURL       string
}

// Load reports every missing or invalid setting at once, so that nobody has to
// fix a new installation one restart at a time.
func Load(getenv func(string) string) (Config, error) {
	var problems []error
	required := func(key string) string {
		value := strings.TrimSpace(getenv(key))
		if value == "" {
			problems = append(problems, fmt.Errorf("%s is not set", key))
		}
		return value
	}
	optional := func(key, fallback string) string {
		if value := strings.TrimSpace(getenv(key)); value != "" {
			return value
		}
		return fallback
	}

	cfg := Config{
		ListenAddr:  optional("LISTEN_ADDR", ":8080"),
		DatabaseURL: required("DATABASE_URL"),
		AppSecret:   required("APP_SECRET"),
		StaticDir:   optional("STATIC_DIR", ""),
		Spotify: Spotify{
			ClientID:     required("SPOTIFY_CLIENT_ID"),
			ClientSecret: required("SPOTIFY_CLIENT_SECRET"),
			AccountsURL:  optional("SPOTIFY_ACCOUNTS_URL", "https://accounts.spotify.com"),
			APIURL:       optional("SPOTIFY_API_URL", "https://api.spotify.com/v1"),
		},
	}

	if cfg.AppSecret != "" && len(cfg.AppSecret) < minSecretLength {
		problems = append(problems, fmt.Errorf("APP_SECRET needs at least %d characters", minSecretLength))
	}

	if raw := required("PUBLIC_URL"); raw != "" {
		publicURL, err := parsePublicURL(raw)
		if err != nil {
			problems = append(problems, err)
		}
		cfg.PublicURL = publicURL
	}

	return cfg, errors.Join(problems...)
}

func parsePublicURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("PUBLIC_URL must look like https://jam.example.com, got %q", raw)
	}
	if parsed.Path != "" {
		return nil, errors.New("PUBLIC_URL must not contain a path")
	}
	if parsed.Hostname() == "localhost" {
		return nil, errors.New("PUBLIC_URL must use 127.0.0.1, because Spotify rejects localhost as a redirect address")
	}
	return parsed, nil
}

func (c Config) RedirectURL() string {
	return c.PublicURL.String() + "/api/auth/callback"
}

func (c Config) SecureCookies() bool {
	return c.PublicURL.Scheme == "https"
}
