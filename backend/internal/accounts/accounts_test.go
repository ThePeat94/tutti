package accounts

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/ThePeat94/spotify-sync/internal/fakespotify"
	"github.com/ThePeat94/spotify-sync/internal/spotify"
	"github.com/ThePeat94/spotify-sync/internal/store"
)

func TestAnotherSecretAsksForANewLogin(t *testing.T) {
	fake := httptest.NewServer(fakespotify.NewServer())
	defer fake.Close()
	client := spotify.NewClient(spotify.Config{AccountsURL: fake.URL, APIURL: fake.URL + "/v1"})
	db, reopen := store.OpenTestWithSecrets(t, "first-secret", "second-secret")

	user, err := New(db, client).Login(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	after := New(reopen, client)
	if _, err := after.Spotify(user.ID).Me(t.Context()); !errors.Is(err, spotify.ErrLoginExpired) {
		t.Errorf("with another secret: %v", err)
	}
	if _, err := after.Login(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
	if _, err := after.Spotify(user.ID).Me(t.Context()); err != nil {
		t.Errorf("after the new login: %v", err)
	}
}
