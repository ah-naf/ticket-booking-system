package worker

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"ticketbooking/pkg/redis/redistest"
	"ticketbooking/services/waitingroom/internal/store"
)

func TestTakeAddsUpToRate(t *testing.T) {
	w := New(nil)
	rates := map[int64]int{1: 1, 2: 30, 3: 500, 4: 6000}
	sum := map[int64]int64{}
	for range 60 {
		for id, rate := range rates {
			sum[id] += w.take(id, rate)
		}
	}
	for id, rate := range rates {
		if sum[id] != int64(rate) {
			t.Errorf("rate %d: admitted %d per minute", rate, sum[id])
		}
	}
}

func TestTwoWorkersDoNotDoubleAdmit(t *testing.T) {
	s := store.New(redistest.New(t))
	ctx := context.Background()

	if err := s.Enable(ctx, 1, 600); err != nil {
		t.Fatal(err)
	}

	for i := range 100 {
		if _, err := s.Join(ctx, 1, fmt.Sprintf("user-%d", i)); err != nil {
			t.Fatal(err)
		}
	}

	var total atomic.Int64
	var wg sync.WaitGroup
	for _, w := range []*Worker{New(s), New(s)} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				total.Add(w.Tick(ctx))
			}
		}()
	}
	wg.Wait()
	if total.Load() != 100 {
		t.Fatalf("popped %d, want 100", total.Load())
	}
}

func TestTickUsesEventRateAndSkipsDisabled(t *testing.T) {
	s := store.New(redistest.New(t))
	ctx := context.Background()
	for _, event := range []int64{1, 2, 3} {
		for i := range 5 {
			if _, err := s.Join(ctx, event, fmt.Sprintf("user-%d", i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	enable := func(event int64, rate int) {
		t.Helper()
		if err := s.Enable(ctx, event, rate); err != nil {
			t.Fatal(err)
		}
	}
	enable(1, 60)
	enable(2, 180)
	w := New(s)

	tick := func(want int64) {
		t.Helper()
		if got := w.Tick(ctx); got != want {
			t.Fatalf("tick: admitted %d, want %d", got, want)
		}
	}
	last := func(event, want int64) {
		t.Helper()
		got, _, err := s.Position(ctx, event, "user-4")
		if err != nil || got != want {
			t.Fatalf("event %d: position %d, %v; want %d", event, got, err, want)
		}
	}

	tick(4)
	last(1, 4)
	last(2, 2)
	last(3, 5)

	enable(1, 120)
	tick(4)
	last(1, 2)

	if err := s.Disable(ctx, 1); err != nil {
		t.Fatal(err)
	}
	tick(0)
	last(1, 2)
}
