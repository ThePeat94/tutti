-- +goose Up
CREATE TABLE users (
    id             text PRIMARY KEY,
    spotify_id     text NOT NULL UNIQUE,
    name           text NOT NULL,
    image_url      text NOT NULL DEFAULT '',
    refresh_token  bytea NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash  bytea PRIMARY KEY,
    user_id     text NOT NULL REFERENCES users ON DELETE CASCADE,
    expires_at  timestamptz NOT NULL
);

CREATE TABLE rooms (
    code         text PRIMARY KEY,
    playing      boolean NOT NULL DEFAULT false,
    position_ms  bigint NOT NULL DEFAULT 0,
    since        timestamptz NOT NULL DEFAULT now(),
    queue        jsonb NOT NULL DEFAULT '[]',
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Everyone has only one Spotify player, so everyone can only be in one room.
CREATE TABLE members (
    user_id    text PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    room_code  text NOT NULL REFERENCES rooms ON DELETE CASCADE,
    joined_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX members_room_code ON members (room_code);

-- +goose Down
DROP TABLE members, rooms, sessions, users;
