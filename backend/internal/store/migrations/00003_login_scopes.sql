-- +goose Up
-- Logins from before this change count as incomplete and are repeated once.
ALTER TABLE users ADD COLUMN scopes text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN scopes;
