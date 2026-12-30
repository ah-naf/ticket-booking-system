package store

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"ticketbooking/pkg/contracts"
	"ticketbooking/pkg/db/dbtest"
	"ticketbooking/pkg/outbox"
	"ticketbooking/services/event/internal/domain"

	"github.com/jackc/pgx/v5/pgxpool"
)

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t, "event", Migrations())
	if err := outbox.Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestMigrationCreatesTablesInEventSchema(t *testing.T) {
	pool := newPool(t)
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
	pool := newPool(t)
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

type message struct {
	Topic, Key, Type string
	Payload          contracts.EventCreated
}

func messages(t *testing.T, pool *pgxpool.Pool) []message {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT topic, key, payload FROM outbox ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []message
	for rows.Next() {
		var m message
		var raw string
		if err := rows.Scan(&m.Topic, &m.Key, &raw); err != nil {
			t.Fatal(err)
		}
		env, err := contracts.DecodeEnvelope([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		m.Type = env.Type
		if err := json.Unmarshal(env.Payload, &m.Payload); err != nil {
			t.Fatal(err)
		}
		if err := m.Payload.Validate(); err != nil {
			t.Fatalf("payload does not satisfy the contract: %v", err)
		}
		out = append(out, m)
	}
	return out
}

func newEvent() domain.Event {
	return domain.Event{Name: "Rock Night", Venue: "City Arena", City: "Dhaka", Category: "concert",
		StartsAt: time.Now().Add(time.Hour).UTC().Truncate(time.Second),
		Seats:    []domain.Seat{{Label: "A1", Price: 100}, {Label: "B1", Price: 200}}}
}

func TestCreateWritesOutboxRowInSameTransaction(t *testing.T) {
	pool := newPool(t)
	e := newEvent()
	id, err := New(pool).Create(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	got := messages(t, pool)
	if len(got) != 1 {
		t.Fatalf("got %d outbox rows, want 1", len(got))
	}
	m := got[0]
	want := contracts.EventCreated{EventID: id, Name: e.Name, VenueName: e.Venue, City: e.City, Category: e.Category,
		StartsAt: e.StartsAt, Seats: []contracts.Seat{{Label: "A1", Price: 100}, {Label: "B1", Price: 200}}, Version: 1}
	if m.Topic != "event-created" || m.Type != contracts.TypeEventCreated || m.Key != strconv.FormatInt(id, 10) {
		t.Errorf("topic %q type %q key %q", m.Topic, m.Type, m.Key)
	}
	if !reflect.DeepEqual(m.Payload, want) {
		t.Errorf("payload\n got %+v\nwant %+v", m.Payload, want)
	}
}

func TestUpdateWritesFullSnapshotWithNextVersion(t *testing.T) {
	ctx := context.Background()
	pool := newPool(t)
	st := New(pool)
	id, err := st.Create(ctx, newEvent())
	if err != nil {
		t.Fatal(err)
	}
	next := newEvent()
	next.Seats = nil
	next.Name, next.Venue = "Rock Night II", "Other Hall"
	for i := 0; i < 2; i++ {
		if err := st.Update(ctx, id, next); err != nil {
			t.Fatal(err)
		}
	}
	got := messages(t, pool)
	if len(got) != 3 {
		t.Fatalf("got %d outbox rows, want 3", len(got))
	}
	for i, m := range got[1:] {
		if m.Topic != "event-updated" || m.Type != contracts.TypeEventUpdated || m.Key != strconv.FormatInt(id, 10) {
			t.Errorf("row %d: topic %q type %q key %q", i, m.Topic, m.Type, m.Key)
		}
		if m.Payload.Version != int64(i+2) {
			t.Errorf("row %d: version %d, want %d", i, m.Payload.Version, i+2)
		}
		if m.Payload.Name != "Rock Night II" || m.Payload.VenueName != "Other Hall" {
			t.Errorf("row %d: payload has old details: %+v", i, m.Payload)
		}
		if want := []contracts.Seat{{Label: "A1", Price: 100}, {Label: "B1", Price: 200}}; !reflect.DeepEqual(m.Payload.Seats, want) {
			t.Errorf("row %d: seats %+v, want %+v", i, m.Payload.Seats, want)
		}
	}
}

func TestFailedWritesLeaveNoOutboxRow(t *testing.T) {
	ctx := context.Background()
	pool := newPool(t)
	st := New(pool)
	dup := newEvent()
	dup.Seats = []domain.Seat{{Label: "A1", Price: 100}, {Label: "A1", Price: 100}}
	if _, err := st.Create(ctx, dup); err == nil {
		t.Fatal("want error for duplicate seat label")
	}
	if err := st.Update(ctx, 999, newEvent()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown id: got %v, want ErrNotFound", err)
	}
	if n := len(messages(t, pool)); n != 0 {
		t.Fatalf("got %d outbox rows, want 0", n)
	}
}
