package room

import (
	"fmt"
	"testing"
	"time"
)

// The person with the most to do is the one who only uses their Spotify app.

func TestSkippingInSpotifySkipsForEveryone(t *testing.T) {
	inBubble(t, []string{"ada", "ben", "cleo"}, func(p *party) {
		p.add("a", "b", "c", "d", "e", "f")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].Commands()
		p.players["ben"].PressNext()
		p.wantLed("b", "ada", "ben", "cleo")
		p.players["cleo"].PressNext()
		p.wantLed("c", "ada", "ben", "cleo")

		// Several times in a row, faster than anyone looks.
		p.players["ben"].PressNext()
		p.after(500 * time.Millisecond)
		p.players["ben"].PressNext()
		p.wantLed("e", "ada", "ben", "cleo")
		p.wantOrder("e f")
	})
}

func TestTheAppOfThePersonWhoLeadsIsNotTouched(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		ben := p.players["ben"]
		ben.Commands()
		for name, act := range map[string]func(){
			"next":     ben.PressNext,
			"seek":     func() { ben.Drag(2 * time.Minute) },
			"back":     func() { ben.Drag(time.Minute) },
			"playlist": func() { ben.Start("spotify:playlist:p", tracksOf("p", "q", "r"), 0) },
		} {
			act()
			p.after(10 * time.Second)
			if commands := ben.Commands(); len(commands) > 0 {
				p.Errorf("%s: ben gets %v", name, commands)
			}
			p.wantStatus("ben", StatusInSync)
			p.wantStatus("ada", StatusInSync)
		}
	})
}

func TestSkippingRightAfterTheStart(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d", "e")
		p.play()
		p.after(30 * time.Second)
		for _, next := range []string{"b", "c", "d"} {
			p.players["ada"].PressNext()
			p.after(4 * time.Second)
			if got := p.room.Snapshot().Queue[0].Track.ID; got != next {
				p.Fatalf("the room plays %s, want %s", got, next)
			}
		}
		p.wantLed("d", "ada", "ben")
	})
}

func TestTwoPeopleSkipInSpotifyAtTheSameTime(t *testing.T) {
	inBubble(t, []string{"ada", "ben", "cleo"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		p.players["ada"].PressNext()
		p.after(200 * time.Millisecond)
		p.players["ben"].PressNext()
		p.wantLed("b", "ada", "ben", "cleo")
		p.wantOrder("b c d")
	})
}

func TestPreviousInSpotify(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		p.players["ada"].PressNext()
		p.after(time.Minute)
		p.players["ada"].PressPrevious() // begins the song again
		p.wantLed("b", "ada", "ben")
		p.wantOrder("b c d")

		p.players["ada"].PressPrevious()
		p.after(200 * time.Millisecond)
		p.players["ada"].PressPrevious()
		p.wantLed("a", "ada", "ben")
		p.wantOrder("a b c d")
		p.after(3 * time.Minute)
		p.wantTogether("b", time.Second, "ada", "ben")
		p.wantHeard("b c d", 8*time.Minute, "ada", "ben")
	})
}

func TestPreviousInAPlaylistFromSpotify(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ada"].Start("spotify:playlist:p", tracksOf("p", "q", "r", "s", "t"), 2)
		p.after(time.Minute)
		p.wantOrder("r s t autoplay")
		for range 3 { // to the beginning of r, then to q and p
			p.players["ada"].PressPrevious()
			p.after(100 * time.Millisecond)
		}
		p.wantLed("p", "ada", "ben")
		p.wantOrder("p q r s t autoplay")
	})
}

func TestSeekingInSpotify(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		for _, position := range []time.Duration{2 * time.Minute, time.Minute, 50 * time.Second} {
			p.players["ben"].Drag(position)
			p.wantLed("a", "ada", "ben")
			if at := p.room.Snapshot().Position; (at - position - 8*time.Second).Abs() > time.Second {
				p.Errorf("the room is at %s after a jump to %s", at, position)
			}
		}
	})
}

func TestAnAppThatLoadsDoesNotHoldUpTheRoom(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		for _, pause := range []time.Duration{4 * time.Second, 12 * time.Second, 25 * time.Second} {
			before := time.Now()
			position := p.room.Snapshot().Position
			p.players["ben"].Stall(pause)
			p.after(pause + 15*time.Second)
			if at := p.room.Snapshot().Position; at-position != time.Since(before) {
				p.Errorf("the room went from %s to %s", position, at)
			}
			p.wantTogether("a", tolerance, "ada", "ben")
		}
	})
}

// The case that was wrong at first: a song from Spotify comes before our own
// ones, even if it was queued just before somebody skips in Tutti.
func TestASongQueuedInSpotifyIsNextAfterASkip(t *testing.T) {
	for _, wait := range []time.Duration{0, time.Second, 5 * time.Second, time.Minute} {
		for name, from := range map[string]Source{"picked": Picked, "playlist": FromPlaylist} {
			t.Run(fmt.Sprint(name, wait), func(t *testing.T) {
				inBubble(t, []string{"ada", "ben"}, func(p *party) {
					p.playNow("ada", from, "a", "b", "c", "d")
					p.after(30 * time.Second)
					p.players["ada"].AddToQueue(lookup("shire"))
					p.after(wait)
					p.must(p.room.Skip(p.ctx, p.itemID("a")))
					p.wantLed("shire", "ada", "ben")
					p.wantOrder("shire b c d")

					p.players["ada"].AddToQueue(lookup("mordor"))
					p.after(wait)
					p.players["ada"].PressNext()
					p.wantLed("mordor", "ada", "ben")
					p.wantOrder("mordor b c d")
				})
			})
		}
	}
}

func TestASongQueuedInSpotifyShowsUpQuickly(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].AddToQueue(lookup("x"))
		p.after(5 * time.Second)
		p.wantOrder("a x b")
	})
}

func TestAPlaylistStartedInSpotifyPlaysForEveryone(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.playNow("ada", FromPlaylist, "a", "b", "c")
		p.after(30 * time.Second)
		p.players["ada"].Commands()
		p.players["ada"].Start("spotify:playlist:p", tracksOf("p", "q", "r", "s"), 1)
		p.wantLed("q", "ada", "ben")
		p.wantOrder("q r s autoplay")

		// Both take turns, and the app of ada goes on with the right songs.
		p.players["ben"].Start("spotify:playlist:x", tracksOf("x", "y", "z"), 0)
		p.wantLed("x", "ada", "ben")
		p.wantOrder("x r y s z autoplay")
		p.wantHeard("x r y s z", 14*time.Minute, "ada", "ben")
	})
}

func TestALongPlaylistFromSpotifyGoesOn(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		var long []string
		for i := range 130 {
			long = append(long, fmt.Sprint(i))
		}
		p.players["ada"].Start("spotify:playlist:p", tracksOf(long...), 0)
		p.after(20 * time.Second)
		p.wantTogether("0", time.Second, "ada", "ben")
		if songs := len(p.room.Snapshot().Queue); songs != MaxSongs {
			p.Errorf("the room has %d songs", songs)
		}
		p.players["ada"].Commands()
		p.players["ben"].Commands()
		p.after(125 * 3 * time.Minute)
		p.wantTogether("125", time.Second, "ada", "ben")
		if commands := p.players["ada"].Commands(); len(commands) > 0 {
			p.Errorf("ada was interrupted by %v", commands)
		}
	})
}

func TestShufflingInSpotify(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ada"].TurnOnShuffle()
		p.players["ada"].Start("spotify:playlist:p", tracksOf("p", "q", "r", "s", "t"), 0)
		p.after(20 * time.Second)
		p.wantTogether("p", time.Second, "ada", "ben")
		if seen, _ := p.players["ada"].Playback(p.ctx); !seen.Shuffle {
			p.Error("shuffle was turned off in the playlist of ada")
		}

		p.players["ada"].Reorder(tracksOf("p", "s", "q", "t", "r"))
		p.after(20 * time.Second)
		p.wantOrder("p s q t r autoplay")
		p.wantHeard("p s q", 7*time.Minute, "ada", "ben")
	})
}

func TestMusicInSpotifyStartsTheRoom(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.after(5 * time.Minute)
		p.players["ben"].Start("spotify:playlist:p", tracksOf("p", "q", "r"), 0)
		p.after(6 * time.Second)
		p.wantLed("p", "ada", "ben")
		p.wantOrder("p q r autoplay")
	})
}

func TestARoomBeginsWithTheMusicThatPlays(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.must(p.manager.Leave(p.ctx, "ada"))
		p.must(p.manager.Leave(p.ctx, "ben"))
		p.players["ada"].Start("spotify:playlist:p", tracksOf("p", "q"), 0)
		p.after(time.Minute)
		var err error
		p.room, err = p.manager.Create(p.ctx, Person{ID: "ada"})
		p.must(err)
		p.after(5 * time.Second)
		p.wantTogether("p", time.Second, "ada")

		p.players["ben"].Choose(lookup("own"))
		_, err = p.manager.Join(p.ctx, Person{ID: "ben"}, p.room.Code)
		p.must(err)
		p.wantLed("p", "ada", "ben")
	})
}

func TestPressingPlayInSpotifyResumesTheRoom(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.must(p.room.Pause(p.ctx))
		p.after(time.Minute)
		p.wantPaused("ada")
		p.players["ada"].PressPlay()
		p.wantLed("a", "ada", "ben")

		p.must(p.room.Pause(p.ctx))
		p.after(time.Minute)
		p.players["ben"].PressNext()
		p.wantLed("b", "ada", "ben")
		p.wantOrder("b c")
	})
}

func TestTheRoomWaitsWhenNobodyListens(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].PressPause()
		p.after(30 * time.Second)
		p.wantTogether("a", time.Second, "ada")
		p.players["ada"].PressPause()
		p.after(10 * time.Minute)
		if snapshot := p.room.Snapshot(); snapshot.Playing || snapshot.Position > 70*time.Second {
			p.Errorf("the room is at %s, playing: %v", snapshot.Position, snapshot.Playing)
		}

		// The room has gone on without ben, and ada is still on the phone.
		p.players["ben"].PressPlay()
		p.after(30 * time.Second)
		p.wantTogether("a", time.Second, "ben")
		if at := p.room.Snapshot().Position; at < 80*time.Second {
			p.Errorf("the room went back to %s", at)
		}
		p.wantPaused("ada")
		p.players["ada"].PressPlay()
		p.after(20 * time.Second)
		p.wantTogether("a", time.Second, "ada", "ben")
	})
}

func TestTheRoomWaitsForAnAppThatWasClosed(t *testing.T) {
	inBubble(t, []string{"ada"}, func(p *party) {
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ada"].Close()
		p.after(time.Hour)
		p.wantOrder("a b c")
		p.players["ada"].Open(phone, true)
		p.players["ada"].PressPlay()
		p.after(80 * time.Second)
		p.wantTogether("a", time.Second, "ada")
	})
}

func TestAPodcastIsNotForTheRoom(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		podcast := lookup("podcast")
		podcast.ID, podcast.Duration = "", time.Hour
		p.add("a", "b", "c")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].Choose(podcast)
		p.after(time.Minute)
		p.wantStatus("ben", StatusElsewhere)
		p.wantTogether("a", time.Second, "ada")
		p.wantHeard("", 5*time.Second, "ben")

		p.players["ben"].Choose(lookup("x"))
		p.after(5 * time.Second)
		p.wantLed("x", "ada", "ben")
	})
}

// People stay in a room for weeks. Their music on the next day is not for it.
func TestNobodyIsStartedTheNextDay(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a")
		p.play()
		p.after(12 * time.Hour)
		p.wantStatus("ada", StatusAsleep)
		p.players["ada"].Start("spotify:playlist:p", tracksOf("p", "q"), 0)
		p.after(time.Minute)
		p.wantPaused("ben")

		p.room.Rejoin("ada", "")
		p.after(10 * time.Second)
		p.wantTogether("p", time.Second, "ada")
		p.wantPaused("ben")
		p.wantStatus("ben", StatusAsleep)
		p.room.Rejoin("ben", "")
		p.wantLed("p", "ada", "ben")
	})
}

func TestOpeningThePageIsEnoughToLeadAgain(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.after(12 * time.Hour)
		p.wantStatus("ada", StatusAsleep)
		p.room.Opened("ada")
		p.after(10 * time.Second)
		p.wantStatus("ada", StatusReady)
		p.players["ada"].Start("spotify:playlist:p", tracksOf("p", "q"), 0)
		p.after(10 * time.Second)
		p.wantLed("p", "ada")

		p.room.Opened("ben")
		p.after(10 * time.Second)
		p.wantStatus("ben", StatusAsleep)
		p.wantPaused("ben")
	})
}

func TestASongQueuedDuringAPauseStarts(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		p.must(p.room.Pause(p.ctx))
		p.after(time.Minute)
		p.players["ben"].AddToQueue(lookup("x"))
		p.players["ben"].AddToQueue(lookup("y"))
		p.players["ben"].PressNext()
		p.after(6 * time.Second)
		p.wantLed("x", "ada", "ben")
		p.wantOrder("x b y c d")
	})
}

// The app of ben was paused in c, which the others have not heard yet.
func TestChoosingASongWhileTheRightOneIsMissing(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.players["ben"].Miss("b")
		p.add("a", "b", "c", "d", "e")
		p.play()
		p.after(3*time.Minute + 30*time.Second)
		p.wantStatus("ben", StatusUnplayable)
		p.players["ben"].AddToQueue(lookup("x"))
		p.players["ben"].PressNext()
		p.after(6 * time.Second)
		p.wantLed("x", "ada", "ben")
		p.wantHeard("x c d", 8*time.Minute, "ada", "ben")
	})
}

func TestARemovedSongIsSkippedInSpotifyToo(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a", "b", "c", "d")
		p.play()
		p.after(30 * time.Second)
		p.must(p.room.Remove(p.ctx, "ada", p.itemID("b")))
		p.players["ben"].PressNext()
		p.wantLed("c", "ada", "ben")
		p.wantOrder("c d")
	})
}

func TestSkippingTheLastSongInSpotify(t *testing.T) {
	inBubble(t, []string{"ada", "ben"}, func(p *party) {
		p.add("a")
		p.play()
		p.after(30 * time.Second)
		p.players["ben"].PressNext()
		p.after(20 * time.Second)
		p.wantOrder("")
		p.wantPaused("ada")
		p.wantPaused("ben")
	})
}

func TestTheRequestsStayWithinALimit(t *testing.T) {
	for people := 1; people <= maxPeople; people++ {
		inBubble(t, []string{"ada", "ben", "cleo", "dan", "eve"}[:people], func(p *party) {
			for i := range 30 {
				p.add(fmt.Sprint(i))
			}
			p.play()
			p.after(time.Minute)
			count := func() (requests int) {
				for _, player := range p.players {
					requests += player.Requests()
				}
				return requests
			}
			count()
			p.after(time.Hour)
			if requests := count(); requests > 4000 {
				p.Errorf("%d people: %d requests per hour", people, requests)
			}
			p.must(p.room.Pause(p.ctx))
			count()
			p.after(time.Hour)
			if requests := count(); requests > 250*people {
				p.Errorf("%d people: %d requests in a paused hour", people, requests)
			}
		})
	}
}
