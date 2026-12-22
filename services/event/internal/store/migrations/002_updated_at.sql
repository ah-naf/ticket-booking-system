-- +goose Up
ALTER TABLE events ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE events DROP COLUMN updated_at;
