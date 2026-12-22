-- +goose Up
CREATE TABLE venues (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    city text NOT NULL,
    UNIQUE (name, city)
);

CREATE TABLE events (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    venue_id bigint NOT NULL REFERENCES venues (id),
    category text NOT NULL,
    starts_at timestamptz NOT NULL
);

CREATE TABLE seat_layout (
    id bigserial PRIMARY KEY,
    event_id bigint NOT NULL REFERENCES events (id),
    label text NOT NULL,
    price integer NOT NULL,
    UNIQUE (event_id, label)
);

-- +goose Down
DROP TABLE seat_layout;
DROP TABLE events;
DROP TABLE venues;
