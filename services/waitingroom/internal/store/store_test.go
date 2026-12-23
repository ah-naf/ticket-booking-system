package store

import (
	"context"
	"testing"
	"ticketbooking/pkg/redis/redistest"
)

func TestJoinKeepsFirstPosition(t *testing.T) {
	s := New(redistest.New(t))
	ctx := context.Background()

	join := func(event int64, user string, want int64) {
		t.Helper()
		got, err := s.Join(ctx, event, user)
		if err != nil || got != want {
			t.Fatalf("join %d %s: got %d, %v; want %d", event, user, got, err, want)
		}
	}
	join(1, "alice", 1)
	join(1, "bob", 2)
	join(1, "alice", 1)
	join(2, "bob", 1)

	if _, queued, err := s.Position(ctx, 1, "carol"); err != nil || queued {
		t.Fatalf("carol: queued=%v err=%v", queued, err)
	}
}
