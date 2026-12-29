-- +goose Up
-- The songs in the queue of someone's Spotify app that Tutti has already seen.
ALTER TABLE users ADD COLUMN spotify_queue text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE users DROP COLUMN spotify_queue;
