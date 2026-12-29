package httpapi

import (
	"sync"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

const maxCachedTracks = 5000

// trackCache remembers the songs that people have seen in Tutti. Adding one of
// them then needs no request, which saves the daily quota of the Spotify app.
type trackCache struct {
	mu     sync.Mutex
	tracks map[string]spotify.Track
}

func (c *trackCache) add(tracks []spotify.Track) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tracks == nil || len(c.tracks) > maxCachedTracks {
		c.tracks = map[string]spotify.Track{}
	}
	for _, track := range tracks {
		c.tracks[track.ID] = track
	}
}

func (c *trackCache) get(id string) (spotify.Track, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	track, ok := c.tracks[id]
	return track, ok
}
