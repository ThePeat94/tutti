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
and without a request. If the queue changes, Tutti sends the new list just before the current song ends.

**One worker per listener.** It compares what Spotify reports with the clock of the room and decides:

| Spotify reports                          | Tutti does                                                                   |
| ---------------------------------------- | ---------------------------------------------------------------------------- |
| Right song, less than 3 seconds off      | Nothing, because every correction is audible                                 |
| Right song, more than that               | Seeks once, then waits longer after each further attempt                     |
| Paused, or other music                   | Leaves this person alone until they rejoin or press play in Spotify          |
| No open app                              | Tries again every 10 seconds, for 10 minutes                                 |
| Another song from the list               | Sends the current song again                                                 |

**The list is only sent if there is no other way.** An app that loads a song starts it over before it jumps to the
position. So a jump becomes a seek, a skip becomes "next song", and after a pause the app just resumes. If an app refuses
one of these, it gets the list.

**Commands are sent early.** Every app reacts at its own speed. After a start or a seek, the worker measures the
difference and sends the next one that much earlier. The log shows every command and the difference that followed.

The rules are in [`judge.go`](../backend/internal/room/judge.go), a function without side effects. The
[scenario tests](../backend/internal/room/room_test.go) run whole evenings with simulated apps in virtual time, in
milliseconds.

## Decisions

**The server controls playback, not the browser.** Phones suspend browser tabs in the background. With the server in
charge, the page can be closed. The price is that the server stores refresh tokens. They are encrypted with a key that
is not in the database.

**Server-sent events instead of WebSockets.** Updates only flow to the browser, and commands are ordinary requests.
Browsers reconnect on their own, and every message contains the whole room, so no message has to be repeated.

**One process.** Rooms live in memory and are saved with every change. A restart takes seconds and does not stop the
music. Several instances would need to agree on who controls which listener. With five people per Spotify app, that is
not worth it.

**Everyone's songs take turns.** The room keeps one list, because that is what Spotify needs. The songs of one person in
it are their own queue: adding, removing and moving only change what they play when it is their turn.

**The queue is one JSON column.** It is always read and written as a whole. A table with positions would add
transactions and no benefit.

**A simulated Spotify instead of recorded answers.** Synchronizing is hard because of delays, closed apps and music that
Spotify picks itself. The simulation has all of these, so the tests cover what recorded answers cannot.
