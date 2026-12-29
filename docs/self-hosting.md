# Host Tutti yourself

You need a computer or server with Docker, a Spotify Premium account and about ten minutes.

## 1. Create a Spotify app

Spotify only lets registered apps control playback, and it limits private apps to a few people. That is why every
installation of Tutti needs its own app.

1. Open the [Spotify dashboard](https://developer.spotify.com/dashboard) and click **Create app**.
2. Choose any name and description. Under **APIs used**, select **Web API**.
3. Enter the redirect address:
   - to try it on your computer: `http://127.0.0.1:8080/api/auth/callback`
   - on a server: `https://jam.example.com/api/auth/callback`
4. Open the settings of the app and copy the client ID and the client secret.
5. Under **User Management**, add the name and the Spotify email address of everyone who should listen with you.
   Spotify allows five people besides you.

## 2. Start Tutti

GitHub builds an image for Intel, AMD and ARM after every change that passes all tests. So you only need one file and
your settings:

```sh
mkdir tutti && cd tutti
curl -O https://raw.githubusercontent.com/ThePeat94/tutti/main/compose.yaml
cat > .env <<EOF
PUBLIC_URL=http://127.0.0.1:8080
SPOTIFY_CLIENT_ID=
SPOTIFY_CLIENT_SECRET=
APP_SECRET=$(openssl rand -hex 32)
POSTGRES_PASSWORD=$(openssl rand -hex 24)
EOF
chmod 600 .env
```

Add the client ID and the client secret to `.env`. On a server, also change `PUBLIC_URL`. Then:

```sh
docker compose up -d --wait
```

To build Tutti yourself instead, clone the repository and use `make env` and `make up`:

```sh
git clone https://github.com/ThePeat94/tutti.git && cd tutti
```

Open the address from `PUBLIC_URL`. On your own computer that is http://127.0.0.1:8080, not `localhost`, which Spotify
rejects.

You can test with phones before you have a server: log in on the computer, once per person and browser profile, and
open Spotify on the phones. Tutti controls the Spotify app wherever it runs.

## 3. Add HTTPS on a server

Phones and friends need an address with HTTPS. Tutti itself only listens on `127.0.0.1:8080`, so nothing is public until
a reverse proxy forwards to it.

**You have no web server yet:** add the line `COMPOSE_PROFILES=https` to `.env` and start Tutti again. Caddy then runs
next to it and gets a certificate by itself. The ports 80 and 443 have to be free.

**You have nginx:** use [deploy/nginx.conf](../deploy/nginx.conf) as a template. The important part is
`proxy_buffering off`, because otherwise live updates arrive late.

If port 8080 is taken, set `PORT` in `.env`.

On a phone, open Tutti in the browser and choose **Add to Home Screen**. Then it starts without the bars of the browser and
has more space.

## Update, back up, restore

| Task    | Command                                                                                                                                 |
| ------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| Update  | `docker compose pull && docker compose up -d --wait`                                                                                    |
| Back up | `docker compose exec -T db pg_dump -U tutti -Fc tutti > tutti.dump`                                                                     |
| Restore | `docker compose stop app && docker compose exec -T db pg_restore -U tutti -d tutti --clean < tutti.dump && docker compose up -d --wait` |

If you have cloned the repository, `git pull && make up` updates Tutti, and `make backup` writes to `backups/`. For a
certain version, add `TUTTI_VERSION=` with the first 12 characters of its commit to `.env`.

Backups contain the Spotify logins of everyone, encrypted with `APP_SECRET`. Keep a copy of `.env` in your password manager
and not next to the backups, because together they give access to these accounts. If you lose the secret, everyone has to
log in again, and nothing else is lost.

An update restarts the server within seconds. Some updates need more permissions, then everyone has to log in again. The music does not stop, because every Spotify app already knows the next
songs.

## If something does not work

| What you see                                  | Reason and solution                                                                              |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| "INVALID_CLIENT: Invalid redirect URI"        | The address in the dashboard and `PUBLIC_URL` differ. Compare them character by character.       |
| "Spotify does not let you in yet"             | Add the person under **User Management** in the dashboard, then let them log in again.           |
| "Open Spotify to listen"                      | Open the Spotify app and press play once. Phones sign off some time after the music has stopped. |
| Someone is off by several seconds in each song | Turn off **Crossfade** in their Spotify settings.                                                |
| "Your Spotify login has expired"              | Spotify asks for a new login every six months. An update that needs more permissions does too.   |
| "You have not listened for hours"             | Tutti stops looking at an app after three hours without music. Open the page or press **Rejoin**. |
| "Spotify allows this server no more requests" | Spotify limits the requests of a developer account per day. Everything works again after a while. |
