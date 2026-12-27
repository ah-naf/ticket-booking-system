package outbox

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakePublisher struct {
	mu   sync.Mutex
	seen map[int64]int
	fail map[int64]bool // ids that are not delivered
	err  error          // whole call fails
	wait time.Duration
}

func (f *fakePublisher) Publish(ctx context.Context, rows []Row) ([]int64, error) {
	time.Sleep(f.wait)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	if f.seen == nil {
		f.seen = map[int64]int{}
	}
	var sent []int64
	var err error
	for _, r := range rows {
		if f.fail[r.ID] {
			err = errors.New("row rejected")
			continue
		}
		f.seen[r.ID]++
		sent = append(sent, r.ID)
	}
	return sent, err
}

func TestRelayPublishesAndMarksRows(t *testing.T) {
	pool := newPool(t)
	insertRows(t, pool, "booking-rejected", 3)
	pub := &fakePublisher{}
	n, err := NewRelay(pool, pub, 0).Once(context.Background())
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if done, pending := counts(t, pool); done != 3 || pending != 0 {
		t.Fatalf("published %d pending %d", done, pending)
	}
	if n, _ := NewRelay(pool, pub, 0).Once(context.Background()); n != 0 {
		t.Fatalf("second round sent %d, want 0", n)
	}
}

func TestRelayTakesAtMostTenRows(t *testing.T) {
	pool := newPool(t)
	insertRows(t, pool, "booking-rejected", 25)
	n, _ := NewRelay(pool, &fakePublisher{}, 0).Once(context.Background())
	if n != 10 {
		t.Fatalf("n=%d, want 10", n)
	}
}

func TestPublisherDownKeepsRowsAndResumes(t *testing.T) {
	pool := newPool(t)
	insertRows(t, pool, "booking-rejected", 3)
	ctx := context.Background()
	down := &fakePublisher{err: errors.New("sns down")}
	if _, err := NewRelay(pool, down, 0).Once(ctx); err == nil {
		t.Fatal("want error")
	}
	if done, pending := counts(t, pool); done != 0 || pending != 3 {
		t.Fatalf("while down: published %d pending %d", done, pending)
	}
	up := &fakePublisher{}
	if n, err := NewRelay(pool, up, 0).Once(ctx); err != nil || n != 3 {
		t.Fatalf("after recovery n=%d err=%v", n, err)
	}
}

func TestPartialFailureKeepsOnlyTheFailedRow(t *testing.T) {
	pool := newPool(t)
	insertRows(t, pool, "booking-rejected", 3)
	var failID int64
	pool.QueryRow(context.Background(), `SELECT id FROM outbox ORDER BY id OFFSET 1 LIMIT 1`).Scan(&failID)
	pub := &fakePublisher{fail: map[int64]bool{failID: true}}
	n, err := NewRelay(pool, pub, 0).Once(context.Background())
	if err == nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if done, pending := counts(t, pool); done != 2 || pending != 1 {
		t.Fatalf("published %d pending %d", done, pending)
	}
}

func TestTwoRelaysNeverPublishTheSameRow(t *testing.T) {
	pool := newPool(t)
	insertRows(t, pool, "booking-rejected", 20)
	pub := &fakePublisher{wait: 100 * time.Millisecond}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := NewRelay(pool, pub, 0)
			for {
				if n, err := r.Once(context.Background()); err != nil || n == 0 {
					return
				}
			}
		}()
	}
	wg.Wait()
	if len(pub.seen) != 20 {
		t.Fatalf("%d rows published, want 20", len(pub.seen))
	}
	for id, n := range pub.seen {
		if n != 1 {
			t.Fatalf("row %d published %d times", id, n)
		}
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	pool := newPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { NewRelay(pool, &fakePublisher{}, 10*time.Millisecond).Run(ctx); close(done) }()
	insertRows(t, pool, "booking-rejected", 2)
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not stop")
	}
	if _, pending := counts(t, pool); pending != 0 {
		t.Fatalf("%d rows still pending", pending)
	}
}
