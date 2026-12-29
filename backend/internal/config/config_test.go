package config

import (
	"strings"
	"testing"
)

func validEnv() map[string]string {
	return map[string]string{
		"PUBLIC_URL":            "https://jam.example.com/",
		"DATABASE_URL":          "postgres://localhost/tutti",
		"APP_SECRET":            strings.Repeat("s", minSecretLength),
		"SPOTIFY_CLIENT_ID":     "id",
		"SPOTIFY_CLIENT_SECRET": "secret",
	}
}

func load(env map[string]string) (Config, error) {
	return Load(func(key string) string { return env[key] })
}

func TestLoadUsesDefaults(t *testing.T) {
	cfg, err := load(validEnv())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != ":8080" || cfg.Spotify.APIURL != "https://api.spotify.com/v1" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	if got := cfg.RedirectURL(); got != "https://jam.example.com/api/auth/callback" {
		t.Errorf("redirect URL = %s", got)
	}
	if !cfg.SecureCookies() {
		t.Error("cookies must be secure behind https")
	}
}

func TestLoadReportsAllProblemsAtOnce(t *testing.T) {
	_, err := load(map[string]string{"APP_SECRET": "short"})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, key := range []string{"PUBLIC_URL", "DATABASE_URL", "APP_SECRET", "SPOTIFY_CLIENT_ID", "SPOTIFY_CLIENT_SECRET"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error does not mention %s: %v", key, err)
		}
	}
}

func TestLoadRejectsUnusablePublicURLs(t *testing.T) {
	for _, raw := range []string{"jam.example.com", "ftp://jam.example.com", "https://example.com/jam", "http://localhost:8080"} {
		env := validEnv()
		env["PUBLIC_URL"] = raw
		if _, err := load(env); err == nil {
			t.Errorf("%s was accepted", raw)
		}
	}
}
