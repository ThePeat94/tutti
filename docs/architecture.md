# Architecture

Tutti never touches audio. It tells the Spotify app of every listener what to play and when, and checks whether that
worked.

```mermaid
flowchart LR
  B[Browser] -- "REST: play, skip, add" --> A
  A -- "live updates (SSE)" --> B
  subgraph Server
    A[HTTP API] --> R[Room: queue and clock]
    R --> L1[Listener worker: Ada]
    R --> L2[Listener worker: Ben]
    R --> D[(Postgres)]
  end
  L1 & L2 -- Web API --> S[Spotify]
  S --> P1[Ada's iPhone]
  S --> P2[Ben's laptop]
```

| Package                | Responsibility                                                             |
| ---------------------- | -------------------------------------------------------------------------- |
| `internal/room`        | Queue, clock and sync engine. Knows nothing about HTTP or Postgres.        |
| `internal/spotify`     | The part of the Spotify Web API that Tutti needs, including its rate limit |
| `internal/accounts`    | Login and fresh access tokens                                              |
| `internal/store`       | Postgres, migrations and encrypted refresh tokens                          |
| `internal/httpapi`     | JSON API, sessions, live updates and the built web app                     |
| `internal/fakespotify` | A simulated Spotify for tests, development and the demo                    |

## How everyone stays together

**A room is a clock, not a stream of commands.** It stores the current song and the time when it started. The position
follows from that, so songs change on schedule even if nobody is connected.

**Spotify gets a list of songs, not one at a time.** Each app plays from one song to the next by itself, without a gap
and without a request. If the queue changes, Tutti sends the new list just before the current song ends. The last song
is repeated at the end of the list as a marker and paused before it starts over, because Spotify would go on with music
of its own.

**The app that somebody touches leads.** People mostly use Spotify itself, and Tutti in between. So everything that
someone does in their app is meant for the room, as long as the app follows it. The room changes, that app is left
alone, and the others follow.

**One worker per listener.** It compares what Spotify reports with the clock of the room and decides:

| Spotify reports                           | Tutti does                                                                 |
| ----------------------------------------- | -------------------------------------------------------------------------- |
| Right song, less than 3 seconds off       | Nothing, because every correction is audible                               |
| Right song, but the app has fallen behind | Seeks once, then waits longer after each further attempt                   |
| Right song, but the person has moved it   | Moves everyone to the same position                                        |
| Another song that the person has chosen   | Plays it for everyone, with the rest of its playlist after it              |
| Another song that began by itself         | Sends the current song again, three times at most, then waits for the next |
| Paused, or a podcast                      | Leaves this person alone. If nobody else listens, the room pauses too      |
| No open app                               | Tries again every 10 seconds, for 10 minutes                               |

The difficult part is to tell a person from an app. Songs change by themselves, answers are seconds old, some songs are
missing in some countries, and commands take their time. A worker only follows an app that has done what the room wanted
before. Everything that can have another explanation is not a wish.

**A silent room waits for music.** While the room is paused, the workers look at the apps less and less often. The first
music that begins after a silence starts the room again. After three hours they stop, so that nobody's music on the next
day ends up in a room that they have forgotten. Opening the page is enough to go on.

**The list is only sent if there is no other way.** An app that loads a song starts it over before it jumps to the
position. So a jump becomes a seek, a skip becomes "next song", and after a pause the app just resumes. If an app
refuses one of these, it gets the list.

**What people do in Spotify comes first.** Before a command, the worker looks at the app again. So nobody who has just
paused hears music again because someone else skips a song. And if two people skip at the same time, one here and one in
Spotify, it is one song and not two.

**Commands are sent early.** Every app reacts at its own speed. After a start or a seek, the worker measures the
difference and sends the next one that much earlier. The log shows every command and the difference that followed.

The rules are in [`judge.go`](../backend/internal/room/judge.go), a function without side effects, and
[`lead.go`](../backend/internal/room/lead.go) turns a wish into a change of the room. The
[scenario tests](../backend/internal/room/room_test.go) run whole evenings with simulated apps in virtual time, in
milliseconds.

## Songs that people queue in Spotify

Every few seconds, before a skip and shortly before a song ends, the worker reads the queue of the app. Spotify plays
songs that a person has queued before the rest of the list, so everything in front of the known list is new and moves to
that person's queue in the room. There it comes before their other songs, as in Spotify itself. The turns of the others
stay.

Spotify offers no way to remove a song from its queue, so it stays there and wants to be played next. Tutti prevents
that by sending the list again just before the current song ends. If the queued song is the next one in the room anyway,
the app may simply go on. Tutti remembers in the database which songs it has already taken over, so nobody's song
appears twice. If someone's queue in the room is full, the song waits in Spotify until there is space. If Tutti cannot
find its own list in the queue, for example behind 30 other songs, it takes over nothing and sends the list again before
every change.

Spotify does not document how its queue behaves. The simulation contains our assumptions: queued songs survive a new
list and play before it. A [test with random evenings](../backend/internal/room/evening_test.go) lets five people pause,
skip, queue, start playlists and close their apps in every order, while the server restarts and one of them lives where
some songs are missing. The room may only change if somebody has done something. Checks with real apps are still open.

## Limits

Spotify counts all requests of one developer account together, and does not say how many it allows. A room therefore
asks at most about once per second while it plays, no matter how many people are in it. That is up to 4000 requests an
hour. Alone or in pairs, each app is asked every 2 seconds, and with five people every 5 seconds, in turn for the song
and for the queue. In a paused room it is less than 250 an hour for each person. If the limit is reached, the music goes
on from the list that the apps already have.

A room takes five people, and everyone can have 100 songs waiting.

## Decisions

**The server controls playback, not the browser.** Phones suspend browser tabs in the background. With the server in
charge, the page can be closed. The price is that the server stores refresh tokens. They are encrypted with a key that
is not in the database.

**Server-sent events instead of WebSockets.** Updates only flow to the browser, and commands are ordinary requests.
Browsers reconnect on their own, and the first message contains the whole room, so no message has to be repeated. After
that, the queue only follows when it has changed, because it is by far the largest part and phones pay for it.

**One process.** Rooms live in memory and are saved with every change. A restart takes seconds and does not stop the
music. Every worker saves what it knows about its app: the loaded list, the queued songs, and whether the person has
paused. Afterwards it goes on from there instead of guessing. Several instances would need to agree on who controls
which listener. With five people per Spotify app, that is not worth it.

**Other music in Spotify is for everyone, a pause is not.** Someone who starts a playlist in Spotify while they are in a
room wants to share it. Whoever wants to listen alone leaves the room. A pause is different: a phone call or headphones
that fall out should not stop the music of the others.

**Everyone's songs take turns.** The room keeps one list, because that is what Spotify needs. The songs of one person in
it are their own queue: adding, removing and moving only change what they play when it is their turn.

**A tap plays at once, a swipe waits.** A song that someone taps replaces the current one for everyone, like a skip. The
queue stays. A playlist goes on with its other songs, and it works like in Spotify: songs that someone picks one by one
come before the rest of the playlist, and the next playlist takes its place. So nobody waits for 99 songs, and a long
playlist never makes a queue too full for one more song.

**The queue is one JSON column.** It is always read and written as a whole. A table with positions would add
transactions and no benefit.

**A simulated Spotify instead of recorded answers.** Synchronizing is hard because of delays, closed apps and music that
Spotify picks itself. The simulation has all of these, so the tests cover what recorded answers cannot.
