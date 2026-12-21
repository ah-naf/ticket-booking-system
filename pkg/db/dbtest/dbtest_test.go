package dbtest

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"ticketbooking/pkg/db"
)

func TestNewAppliesMigrationsAndRolesAreIsolated(t *testing.T) {
	ctx := context.Background()
	pool := New(t, "event", fstest.MapFS{"001_events.sql": {Data: []byte("-- +goose Up\nCREATE TABLE events (id int);\n-- +goose Down\nDROP TABLE events;\n")}})
	if _, err := pool.Exec(ctx, "INSERT INTO events VALUES (1)"); err != nil {
		t.Fatal(err)
	}

	hostPort := start(t)
	booking, err := db.Open(ctx, url(hostPort, "booking"), "booking")
	if err != nil {
		t.Fatal(err)
	}
	defer booking.Close()
	if _, err := booking.Exec(ctx, "CREATE TABLE seats (id int)"); err != nil {
		t.Fatal(err)
	}
	event, err := db.Open(ctx, url(hostPort, "event"), "event")
	if err != nil {
		t.Fatal(err)
	}
	defer event.Close()
	_, err = event.Exec(ctx, "SELECT * FROM booking.seats")
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("event role read booking.seats: %v", err)
	}
}
