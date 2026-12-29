# Tutti

Listen to the same song at the same second, everyone in their own Spotify app. A self-hosted alternative to Spotify Jam
for up to five friends, on iOS, Android and desktop.

<table>
  <tr>
    <td width="33%"><img src="docs/images/room-phone.webp" alt="The room: cover, controls and five people"></td>
    <td width="33%"><img src="docs/images/swipe-phone.webp" alt="A song is swiped to the right to add it"></td>
    <td width="33%"><img src="docs/images/queue-phone.webp" alt="The queue shows whose song comes when"></td>
  </tr>
</table>

![On a computer, the room stays next to the queue, the search and the library.](docs/images/room.webp)

The room takes the color of the cover. Every person is a light behind the play button: whoever is behind sticks out on
the left, and people in sync add up to white. Songs, artists and covers in the pictures are made up.

## What it does

- **Take turns.** Everyone has their own queue, and Tutti plays one song of each person in turn. So a long playlist does
  not push out the others. "Up next" shows whose song comes when. Only you can move, shuffle or remove your songs.
- **Tap to play, swipe to add.** Tap a song or a playlist, and it starts for everyone. Swipe a song to the right, and it
  waits for your turn instead.
- **Keep using Spotify.** Songs that you add to the queue in your Spotify app move to your queue in Tutti. Whoever pauses
  or plays something else drops out without disturbing the others, and rejoins with one tap.
- **Stay together.** Tutti measures how fast each app reacts and sends commands earlier to slow ones. Everyone in the
  room can play, pause and skip.
- **Close the page.** The server controls the music. The page is only a remote control, and phones can add it to the home
  screen.
- **Survive trouble.** Spotify gets the next songs in advance, so the music goes on during a lost connection, a rate
  limit or an update of the server.

## Try it

You need Docker. This starts Tutti with a simulated Spotify, so no account is necessary:

```sh
make demo
```

Open http://127.0.0.1:8080, log in as Ada, start a room and play a playlist. Then open the invitation in a private window
and log in as Ben. There is no sound, but both simulated apps play.

## Host it for your friends

```sh
make env    # creates .env, add your Spotify client ID and secret
make up
```

[Host Tutti yourself](docs/self-hosting.md) explains the Spotify app, HTTPS, backups and updates.

Good to know before you start:

- Everyone needs **Spotify Premium**. Without it, Spotify does not let other apps start songs.
- Spotify limits private apps to **five people besides you**, so every group needs its own installation.
- Expect a difference of about a second. That is fine in different places, but not for two speakers in one room.
- Spotify's [developer policy](https://developer.spotify.com/policy) forbids playing from one source to several
  listeners. In Tutti, everyone streams with their own account. Whether Spotify sees it the same way is not settled, so
  keep it private and non-commercial.

## How it works

```mermaid
flowchart LR
  R[Room: queue and clock] --> A[Worker for Ada] --> SA[Spotify on her iPhone]
  R --> B[Worker for Ben] --> SB[Spotify on his laptop]
  SA -. "position" .-> A
  SB -. "position" .-> B
```

A room is a clock: it knows the song and when it started. One worker per person compares that with what their Spotify app
reports, and corrects it only if the difference is worth the interruption. [Architecture](docs/architecture.md) explains
the rules and the decisions behind them.

Go, Postgres, React and TypeScript. The backend has two direct dependencies, the Postgres driver and the migration tool.

## Develop

You need Go 1.27, Node 24 and Docker.

```sh
make install
make dev      # live reload on http://127.0.0.1:5173, with the simulated Spotify
make check    # style, types and unit tests
make e2e      # up to five people in their own browsers, in desktop and phone size
```

The first run of `make e2e` needs a browser: `cd frontend && npx playwright install chromium`.

## Status

All tests run against the simulated Spotify. Measurements with real phones are still open.

The code was written by Claude Code. A person set the goals and decides what gets in.

## License

[MIT](LICENSE). Tutti is not affiliated with or endorsed by Spotify.
