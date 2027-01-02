package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ticketbooking/pkg/contracts"
	"ticketbooking/pkg/db/dbtest"
)

var t0 = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

func msg(t *testing.T, p contracts.Payload, at time.Time) contracts.Envelope {
	t.Helper()
	data, err := contracts.Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	env, err := contracts.DecodeEnvelope(data)
	if err != nil {
		t.Fatal(err)
	}
	env.OccurredAt = at
	return env
}

func registered(email string) contracts.UserRegistered {
	return contracts.UserRegistered{UserID: "u1", Email: email, Name: "Ada"}
}

func updated(email string) contracts.UserUpdated { return contracts.UserUpdated(registered(email)) }

func apply(t *testing.T, pool *pgxpool.Pool, env contracts.Envelope) error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := HandleUser(ctx, tx, env); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func mustApply(t *testing.T, pool *pgxpool.Pool, env contracts.Envelope) {
	t.Helper()
	if err := apply(t, pool, env); err != nil {
		t.Fatal(err)
	}
}

func TestRegisteredCreatesContactInNotificationSchema(t *testing.T) {
	pool := dbtest.New(t, "notification", Migrations())
	mustApply(t, pool, msg(t, registered("ada@example.com"), t0))

	c, err := New(pool).Contact(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if c.Email != "ada@example.com" || c.Phone != "" || !c.UpdatedAt.Equal(t0) || !reflect.DeepEqual(c.Channels, []string{"email"}) {
		t.Fatalf("contact = %+v", c)
	}

	var schema string
	if err := pool.QueryRow(context.Background(), `SELECT table_schema FROM information_schema.tables WHERE table_name = 'user_contact'`).Scan(&schema); err != nil || schema != "notification" {
		t.Fatalf("schema = %q, err %v", schema, err)
	}
}

func TestUpdatedReplacesEmailAndKeepsOtherColumns(t *testing.T) {
	pool := dbtest.New(t, "notification", Migrations())
	mustApply(t, pool, msg(t, registered("old@example.com"), t0))
	if _, err := pool.Exec(context.Background(), `UPDATE user_contact SET phone = '+8801', channels = '{email,sms}'`); err != nil {
		t.Fatal(err)
	}

	mustApply(t, pool, msg(t, updated("new@example.com"), t0.Add(time.Minute)))

	c, err := New(pool).Contact(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if c.Email != "new@example.com" || c.Phone != "+8801" || !reflect.DeepEqual(c.Channels, []string{"email", "sms"}) || !c.UpdatedAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("contact = %+v", c)
	}
}

func TestOutOfOrderMessageDoesNotOverwriteNewerData(t *testing.T) {
	pool := dbtest.New(t, "notification", Migrations())
	mustApply(t, pool, msg(t, updated("newest@example.com"), t0.Add(2*time.Minute)))
	mustApply(t, pool, msg(t, updated("middle@example.com"), t0.Add(time.Minute)))
	mustApply(t, pool, msg(t, registered("first@example.com"), t0))

	c, err := New(pool).Contact(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if c.Email != "newest@example.com" || !c.UpdatedAt.Equal(t0.Add(2*time.Minute)) {
		t.Fatalf("contact = %+v", c)
	}
}

func TestDuplicateMessageLeavesOneUnchangedRow(t *testing.T) {
	pool := dbtest.New(t, "notification", Migrations())
	env := msg(t, registered("ada@example.com"), t0)
	mustApply(t, pool, env)
	mustApply(t, pool, env)
	mustApply(t, pool, msg(t, registered("other@example.com"), t0))

	var n int
	var email string
	if err := pool.QueryRow(context.Background(), `SELECT count(*), min(email) FROM user_contact`).Scan(&n, &email); err != nil {
		t.Fatal(err)
	}
	if n != 1 || email != "ada@example.com" {
		t.Fatalf("rows = %d, email = %q", n, email)
	}
}

func TestOtherMessageTypesAreRejected(t *testing.T) {
	pool := dbtest.New(t, "notification", Migrations())
	env := msg(t, contracts.BookingRejected{BookingID: 1, UserID: "u1", EventID: 1, Reason: "x"}, t0)
	if err := apply(t, pool, env); err == nil {
		t.Fatal("want an error for a message type this handler does not own")
	}
}

func TestContactOfUnknownUserIsNotFound(t *testing.T) {
	pool := dbtest.New(t, "notification", Migrations())
	if _, err := New(pool).Contact(context.Background(), "nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
