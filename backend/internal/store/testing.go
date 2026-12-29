package store

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// OpenTest gives each test its own empty database on the server behind
// TEST_DATABASE_URL.
func OpenTest(t *testing.T) *Store {
	t.Helper()
	return open(t, createTestDatabase(t), "secret")
}

// OpenTestWithSecrets opens the same database twice, as after a change of APP_SECRET.
func OpenTestWithSecrets(t *testing.T, before, after string) (*Store, *Store) {
	t.Helper()
	databaseURL := createTestDatabase(t)
	return open(t, databaseURL, before), open(t, databaseURL, after)
}

func open(t *testing.T, databaseURL, secret string) *Store {
	t.Helper()
	store, err := Open(context.Background(), databaseURL, secret)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	return store
}

func createTestDatabase(t *testing.T) string {
	t.Helper()
	serverURL := os.Getenv("TEST_DATABASE_URL")
	if serverURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, serverURL)
	if err != nil {
		t.Fatal(err)
	}
	name := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		_ = admin.Close(ctx)
	})

	testURL, err := url.Parse(serverURL)
	if err != nil {
		t.Fatal(err)
	}
	testURL.Path = "/" + name
	return testURL.String()
}
