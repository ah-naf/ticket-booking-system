package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const batchSize = 10

type Row struct {
	ID         int64
	Topic, Key string
	Payload    []byte
}

// Publisher sends rows and returns the ids it delivered. An error means some rows were not delivered.
type Publisher interface {
	Publish(ctx context.Context, rows []Row) (sent []int64, err error)
}

type Relay struct {
	pool     *pgxpool.Pool
	pub      Publisher
	interval time.Duration
}

func NewRelay(pool *pgxpool.Pool, pub Publisher, interval time.Duration) *Relay {
	if interval <= 0 {
		interval = 200 * time.Millisecond
	}
	return &Relay{pool, pub, interval}
}

// Once publishes up to batchSize unpublished rows and returns how many were marked published. The rows stay
// locked while SNS is called, so a second relay skips them. If the process dies before the commit, the rows are
// unlocked and unpublished, and the next round sends them again
func (r *Relay) Once(ctx context.Context) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rs, err := tx.Query(
		ctx,
		`SELECT id, topic, key, payload FROM outbox WHERE published_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`,
		batchSize,
	)
	if err != nil {
		return 0, err
	}

	var batch []Row
	for rs.Next() {
		var row Row
		var payload string
		if err := rs.Scan(&row.ID, &row.Topic, &row.Key, &payload); err != nil {
			rs.Close()
			return 0, err
		}
		row.Payload = []byte(payload)
		batch = append(batch, row)
	}
	rs.Close()
	if err := rs.Err(); err != nil || len(batch) == 0 {
		return 0, err
	}

	sent, pubErr := r.pub.Publish(ctx, batch)
	if len(sent) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE id = ANY($1)`, sent); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	return len(sent), pubErr
}

// Run publishes until ctx is cancelled. It sleeps only when there is nothing to send or the last round failed.
func (r *Relay) Run(ctx context.Context) {
	for ctx.Err() == nil {
		n, err := r.Once(ctx)
		if err != nil {
			slog.Error("outbox relay", "err", err)
		}

		if n == 0 || err != nil {
			select {
			case <-ctx.Done():
			case <-time.After(r.interval):
			}
		}
	}
}
