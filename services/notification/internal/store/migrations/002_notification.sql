-- +goose Up
CREATE TABLE notification (
    id bigserial PRIMARY KEY,
    user_id text NOT NULL,
    type text NOT NULL,
    channel text NOT NULL DEFAULT 'email',
    to_address text NOT NULL,
    dedupe_key text NOT NULL UNIQUE,
    status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sent', 'failed')),
    attempts int NOT NULL DEFAULT 0,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz
);

-- +goose Down
DROP TABLE notification;
