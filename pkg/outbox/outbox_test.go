package outbox

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"ticketbooking/pkg/contracts"
	"ticketbooking/pkg/db/dbtest"
)

var businessTable = fstest.MapFS{"001_things.sql": {Data: []byte("-- +goose Up\nCREATE TABLE things (id int);\n-- +goose Down\nDROP TABLE things;\n")}}

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t, "event", businessTable)
	if err := Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func message(t *testing.T, id int64) []byte {
	t.Helper()
	b, err := contracts.Encode(contracts.BookingRejected{BookingID: id, UserID: "u1", EventID: 42, Reason: "booking_cancelled"})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func insertRows(t *testing.T, pool *pgxpool.Pool, topic string, n int) {
	t.Helper()
	ctx := context.Background()
	for i := 1; i <= n; i++ {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := Insert(ctx, tx, topic, "101", message(t, int64(i))); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func counts(t *testing.T, pool *pgxpool.Pool) (published, pending int) {
	t.Helper()
	err := pool.QueryRow(context.Background(),
		`SELECT count(*) FILTER (WHERE published_at IS NOT NULL), count(*) FILTER (WHERE published_at IS NULL) FROM outbox`).Scan(&published, &pending)
	if err != nil {
		t.Fatal(err)
	}
	return
}

func TestMigrateTwiceIsHarmless(t *testing.T) {
	pool := newPool(t)
	if err := Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
}

func TestRollbackLeavesNoOutboxRow(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO things VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	if err := Insert(ctx, tx, "booking-rejected", "101", message(t, 1)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var things, rows int
	pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM things), (SELECT count(*) FROM outbox)`).Scan(&things, &rows)
	if things != 0 || rows != 0 {
		t.Fatalf("after rollback: %d things, %d outbox rows", things, rows)
	}
}

func TestInsertRejectsBadInput(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()
	for name, c := range map[string]struct{ topic, key, payload string }{
		"not an envelope": {"booking-rejected", "101", `{"hello":"world"}`},
		"not json":        {"booking-rejected", "101", `nope`},
		"empty key":       {"booking-rejected", "", string(message(t, 1))},
		"empty topic":     {"", "101", string(message(t, 1))},
	} {
		t.Run(name, func(t *testing.T) {
			tx, _ := pool.Begin(ctx)
			defer tx.Rollback(ctx)
			if err := Insert(ctx, tx, c.topic, c.key, []byte(c.payload)); err == nil {
				t.Fatal("want error")
			}
		})
	}
}
