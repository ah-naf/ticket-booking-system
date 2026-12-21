package redis_test

import (
	"context"
	"testing"

	"ticketbooking/pkg/redis"
	"ticketbooking/pkg/redis/redistest"
)

func TestOpenFailsWhenRedisDown(t *testing.T) {
	if _, err := redis.Open(context.Background(), "127.0.0.1:1"); err == nil {
		t.Fatal("want ping error")
	}
}

func TestRegisterAndRun(t *testing.T) {
	ctx := context.Background()
	c := redistest.New(t)
	c.Register("incr_below", `
local n = tonumber(redis.call('GET', KEYS[1]) or '0')
if n >= tonumber(ARGV[1]) then return 0 end
redis.call('INCR', KEYS[1])
return 1`)

	var got []int64
	for i := 0; i < 3; i++ {
		v, err := c.Run(ctx, "incr_below", []string{"k"}, 2)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, v.(int64))
	}
	if got[0] != 1 || got[1] != 1 || got[2] != 0 {
		t.Fatalf("got %v, want [1 1 0]", got)
	}
	if _, err := c.Run(ctx, "nope", nil); err == nil {
		t.Fatal("want error for unregistered script")
	}
}
