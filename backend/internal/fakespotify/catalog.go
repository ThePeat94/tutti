package fakespotify

import (
	"slices"
	"strconv"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/spotify"
)

// All songs, artists and covers are made up.
var catalog = makeCatalog([][3]string{
	{"Night Bus Home", "Paper Lanterns", "214"},
	{"Second Balcony", "Marlow & the Tides", "187"},
	{"Warm Static", "Halden", "241"},
	{"Kitchen Light", "Paper Lanterns", "198"},
	{"Two Cities, One Rain", "Ines Aurelio", "226"},
	{"Slow Elevator", "The Quiet Machines", "173"},
	{"Postcard From Nowhere", "Ines Aurelio", "205"},
	{"Copper Sky", "Halden", "259"},
	{"Left at the Bakery", "Tomasz Lind", "162"},
	{"Every Other Sunday", "Marlow & the Tides", "231"},
	{"Harbour Lights", "Velvet Transit", "248"},
	{"Borrowed Umbrella", "Tomasz Lind", "181"},
	{"Last Train, First Coffee", "Velvet Transit", "219"},
	{"Orbit Song", "The Quiet Machines", "276"},
	{"Intermission", "The Quiet Machines", "15"},
	{"Encore", "The Quiet Machines", "20"},
})

type playlist struct {
	id, name string
	from, to int
}

func (p playlist) tracks() []spotify.Track { return catalog[p.from:p.to] }

var playlists = []playlist{
	{"friday", "Friday kitchen", 0, 8},
	{"road", "Long way home", 4, 14},
}

func makeCatalog(rows [][3]string) []spotify.Track {
	tracks := make([]spotify.Track, len(rows))
	for i, row := range rows {
		id := "demo" + strconv.Itoa(i+1)
		seconds, _ := strconv.Atoi(row[2])
		tracks[i] = spotify.Track{
			ID: id, URI: "spotify:track:" + id, Title: row[0], Artists: row[1],
			ImageURL: cover(row[0]), CoverURL: cover(row[0]), Duration: time.Duration(seconds) * time.Second,
		}
	}
	return tracks
}

func findTrack(uri string) spotify.Track {
	index := slices.IndexFunc(catalog, func(track spotify.Track) bool { return track.URI == uri })
	if index < 0 {
		return spotify.Track{}
	}
	return catalog[index]
}
