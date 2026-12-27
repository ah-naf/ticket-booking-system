package outbox

import (
	"context"
	"errors"
	"ticketbooking/pkg/contracts"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS outbox (
	id bigserial PRIMARY KEY,
	topic text NOT NULL,
	key text NOT NULL,
	payload text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	published_at timestamptz
);
CREATE INDEX IF NOT EXISTS outbox_unpublished ON outbox (id) WHERE published_at IS NULL;`

// Migrate creates the outbox table in the pool's schema. It is safe to run on every start.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schema)
	return err
}

func Insert(ctx context.Context, tx pgx.Tx, topic, key string, payload []byte) error {
	if topic == "" || key == "" {
		return errors.New("outbox: topic and key are required")
	}

	if _, err := contracts.DecodeEnvelope(payload); err != nil {
		return err
	}

	_, err := tx.Exec(ctx, `INSERT INTO outbox (topic, key, payload) VALUES ($1, $2, $3)`, topic, key, string(payload))
	return err
}
