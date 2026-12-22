package store

import (
	"context"
	"testing"
	"time"

	"ticketbooking/pkg/db/dbtest"
	"ticketbooking/services/event/internal/domain"
)

func TestMigrationCreatesTablesInEventSchema(t *testing.T) {
	pool := dbtest.New(t, "event", Migrations())
	var n int
	err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM information_schema.tables
		 WHERE table_schema = 'event' AND table_name IN ('venues', 'events', 'seat_layout')`).Scan(&n)
	if err != nil || n != 3 {
		t.Fatalf("tables in schema event: got %d, err %v, want 3", n, err)
	}
}

func TestCreateRollsBackWhenSeatInsertFails(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t, "event", Migrations())
	e := domain.Event{Name: "n", Venue: "v", City: "c", Category: "k", StartsAt: time.Now().Add(time.Hour),
		Seats: []domain.Seat{{Label: "A1", Price: 100}, {Label: "A1", Price: 100}}}
	if _, err := New(pool).Create(ctx, e); err == nil {
		t.Fatal("want error for duplicate seat label")
	}
	for _, table := range []string{"events", "seat_layout", "venues"} {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: got %d rows, err %v, want 0", table, n, err)
		}
	}
}
