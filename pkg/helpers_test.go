package pkg_test

import (
	"context"
	"testing"
	"testing/fstest"

	"ticketbooking/pkg/db/dbtest"
	"ticketbooking/pkg/redis/redistest"
)

// A seat claim: Redis decides who wins, Postgres records the winner.
func TestDBAndRedisHelpersWorkTogether(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t, "booking", fstest.MapFS{"001_claims.sql": {Data: []byte(
		"-- +goose Up\nCREATE TABLE claims (seat text PRIMARY KEY, user_id text NOT NULL);\n-- +goose Down\nDROP TABLE claims;\n")}})
	rc := redistest.New(t)
	rc.Register("claim", `return redis.call('SET', KEYS[1], ARGV[1], 'NX', 'EX', 600) and 1 or 0`)

	for _, user := range []string{"alice", "bob"} {
		won, err := rc.Run(ctx, "claim", []string{"seat:A12"}, user)
		if err != nil {
			t.Fatal(err)
		}
		if won.(int64) == 1 {
			if _, err := pool.Exec(ctx, "INSERT INTO claims VALUES ('A12', $1)", user); err != nil {
				t.Fatal(err)
			}
		}
	}

	var owner string
	if err := pool.QueryRow(ctx, "SELECT user_id FROM claims WHERE seat = 'A12'").Scan(&owner); err != nil || owner != "alice" {
		t.Fatalf("owner %q, err %v", owner, err)
	}
	if got, _ := rc.Get(ctx, "seat:A12").Result(); got != "alice" {
		t.Fatalf("redis holder %q", got)
	}
}
