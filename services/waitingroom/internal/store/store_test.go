package store

import (
	"context"
	"maps"
	"slices"
	"testing"
	"ticketbooking/pkg/redis/redistest"
	"time"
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

func TestAdmit(t *testing.T) {
	r := redistest.New(t)
	s := New(r)
	ctx := context.Background()
	for _, u := range []string{"alice", "bob", "carol"} {
		if _, err := s.Join(ctx, 1, u); err != nil {
			t.Fatal(err)
		}
	}
	if events, err := s.Events(ctx); err != nil || !slices.Equal(events, []int64{1}) {
		t.Fatalf("events: %v, %v", events, err)
	}

	popped, remaining, err := s.Admit(ctx, 1, 2)
	if err != nil || popped != 2 || remaining != 1 {
		t.Fatalf("admit: %d, %d, %v", popped, remaining, err)
	}
	for _, u := range []string{"alice", "bob"} {
		if ttl := r.TTL(ctx, "admitted:1:"+u).Val(); ttl <= 9*time.Minute || ttl > 10*time.Minute {
			t.Errorf("%s ttl: %v", u, ttl)
		}
	}
	if r.Exists(ctx, "admitted:1:carol").Val() != 0 {
		t.Error("carol admitted")
	}

	if _, _, err := s.Admit(ctx, 1, 2); err != nil {
		t.Fatal(err)
	}
	if events, err := s.Events(ctx); err != nil || len(events) != 0 {
		t.Fatalf("empty queue still listed: %v, %v", events, err)
	}
}

func TestAdmitted(t *testing.T) {
	s := New(redistest.New(t))
	ctx := context.Background()
	if _, err := s.Join(ctx, 1, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Admitted(ctx, 1, "alice"); err != nil || ok {
		t.Fatalf("before: %v, %v", ok, err)
	}
	if _, _, err := s.Admit(ctx, 1, 1); err != nil {
		t.Fatal(err)
	}
	ttl, ok, err := s.Admitted(ctx, 1, "alice")
	if err != nil || !ok || ttl <= 9*time.Minute || ttl > 10*time.Minute {
		t.Fatalf("after: %v, %v, %v", ttl, ok, err)
	}
}

func TestConfig(t *testing.T) {
	s := New(redistest.New(t))
	ctx := context.Background()

	check := func(event int64, wantEnabled bool, wantRates map[int64]int) {
		t.Helper()
		enabled, err := s.Enabled(ctx, event)
		if err != nil || enabled != wantEnabled {
			t.Fatalf("enabled %d: %v, %v; want %v", event, enabled, err, wantEnabled)
		}
		rates, err := s.Rates(ctx)
		if err != nil || !maps.Equal(rates, wantRates) {
			t.Fatalf("rates: %v, %v; want %v", rates, err, wantRates)
		}
	}

	check(1, false, map[int64]int{})

	if err := s.Enable(ctx, 1, 60); err != nil {
		t.Fatal(err)
	}
	check(1, true, map[int64]int{1: 60})
	check(2, false, map[int64]int{1: 60})

	if err := s.Enable(ctx, 1, 120); err != nil {
		t.Fatal(err)
	}
	check(1, true, map[int64]int{1: 120})

	if err := s.Disable(ctx, 1); err != nil {
		t.Fatal(err)
	}
	check(1, false, map[int64]int{})
}
