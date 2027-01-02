-- +goose Up
CREATE TABLE user_contact (
    user_id text PRIMARY KEY,
    email text NOT NULL,
    phone text,
    channels text[] NOT NULL DEFAULT '{email}',
    updated_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE user_contact;
