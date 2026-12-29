// Command fakespotify stands in for Spotify, to try Tutti without an account.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/fakespotify"
)

func main() {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	server := &http.Server{Addr: addr, Handler: fakespotify.NewServer(), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Fake Spotify is running on http://%s", addr)
	log.Fatal(server.ListenAndServe())
}
