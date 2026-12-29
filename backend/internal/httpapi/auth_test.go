package httpapi

import (
	"net/http"
	"testing"
)

func TestSignedOutVisitorsSeeNothing(t *testing.T) {
	a := startApp(t)
	a.visitor().send("GET", "/api/me", nil, http.StatusUnauthorized)

	ada := a.login("ada")
	ada.send("GET", "/api/me", nil, http.StatusOK)
	ada.send("POST", "/api/auth/logout", nil, http.StatusNoContent)
	ada.send("GET", "/api/me", nil, http.StatusUnauthorized)
}

func TestALoginWithoutAllScopesIsRepeated(t *testing.T) {
	a := startApp(t)
	a.fake.Scopes = "user-read-playback-state"
	a.login("ada").send("GET", "/api/me", nil, http.StatusUnauthorized)
	a.fake.Scopes = ""
	a.login("ada").send("GET", "/api/me", nil, http.StatusOK)
}

func TestLoginNeedsTheStateOfTheSameBrowser(t *testing.T) {
	a := startApp(t)
	v := a.visitor()
	v.get("/api/auth/callback?code=ada&state=guessed")
	v.send("GET", "/api/me", nil, http.StatusUnauthorized)
}

func TestLocalPath(t *testing.T) {
	for path, want := range map[string]string{
		"/r/ABCD":              "/r/ABCD",
		"":                     "/",
		"https://evil.example": "/",
		"//evil.example":       "/",
		`/\evil.example`:       "/",
		"/%2Fevil.example":     "/",
		"javascript:alert(1)":  "/",
	} {
		if got := localPath(path); got != want {
			t.Errorf("localPath(%q) = %q, want %q", path, got, want)
		}
	}
}
