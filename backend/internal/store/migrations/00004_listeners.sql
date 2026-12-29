-- +goose Up
-- What the worker of a person knows about their Spotify app, to go on after a restart.
ALTER TABLE users ADD COLUMN listener jsonb NOT NULL DEFAULT '{}';
UPDATE users SET listener = jsonb_build_object('upcoming', jsonb_build_object('queued', to_jsonb(spotify_queue)));
ALTER TABLE users DROP COLUMN spotify_queue;

-- +goose Down
ALTER TABLE users ADD COLUMN spotify_queue text[] NOT NULL DEFAULT '{}';
ALTER TABLE users DROP COLUMN listener;
