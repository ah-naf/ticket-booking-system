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
	for _, rate := range []int{1, 30, 500, 6000} {
		w := New(nil, rate)
		var sum int64
		for range 60 {
			sum += w.take()
		}
		if sum != int64(rate) {
			t.Errorf("rate %d: admitted %d per minute", rate, sum)
		}
	}
}

func TestTwoWorkersDoNotDoubleAdmit(t *testing.T) {
	s := store.New(redistest.New(t))
	ctx := context.Background()
	for i := range 100 {
		if _, err := s.Join(ctx, 1, fmt.Sprintf("user-%d", i)); err != nil {
			t.Fatal(err)
		}
	}

	var total atomic.Int64
	var wg sync.WaitGroup
	for _, w := range []*Worker{New(s, 600), New(s, 600)} {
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
