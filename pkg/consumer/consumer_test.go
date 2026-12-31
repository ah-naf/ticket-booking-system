package consumer

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ticketbooking/pkg/awstest"
	"ticketbooking/pkg/contracts"
	"ticketbooking/pkg/db/dbtest"
)

var businessTable = fstest.MapFS{"001_things.sql": {Data: []byte("-- +goose Up\nCREATE TABLE things (id int);\n-- +goose Down\nDROP TABLE things;\n")}}

type env struct {
	pool       *pgxpool.Pool
	f          *awstest.Floci
	queue, dlq string
}

func setup(t *testing.T) env {
	t.Helper()
	pool := dbtest.New(t, "booking", businessTable)
	if err := Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	f := awstest.New(t)
	q, dlq := f.QueueWithDLQ(t, "booking-inventory-q")
	return env{pool, f, q, dlq}
}

// start runs a consumer until the returned stop is called. stop waits for Run to return.
func (e env) start(t *testing.T, workers int, h Handler) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	c := New(e.f.SQS, e.pool, e.queue, h)
	c.Workers = workers
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Error("Run did not return")
		}
	}
	t.Cleanup(stop)
	return stop
}

func (e env) send(t *testing.T, body string) {
	t.Helper()
	if _, err := e.f.SQS.SendMessage(context.Background(), &sqs.SendMessageInput{QueueUrl: aws.String(e.queue), MessageBody: aws.String(body)}); err != nil {
		t.Fatal(err)
	}
}

func (e env) sendEnvelope(t *testing.T) (body string, id string) {
	t.Helper()
	b, err := contracts.Encode(contracts.BookingRejected{BookingID: 1, UserID: "u1", EventID: 42, Reason: "booking_cancelled"})
	if err != nil {
		t.Fatal(err)
	}
	e.send(t, string(b))
	env, _ := contracts.DecodeEnvelope(b)
	return string(b), env.MessageID
}

func (e env) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func eventually(t *testing.T, what string, within time.Duration, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func insertThing(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO things VALUES (1)`)
	return err
}

func TestSuccessCommitsAndDeletes(t *testing.T) {
	e := setup(t)
	var got contracts.Envelope
	e.start(t, 0, func(ctx context.Context, tx pgx.Tx, env contracts.Envelope) error {
		got = env
		return insertThing(ctx, tx)
	})
	_, id := e.sendEnvelope(t)
	eventually(t, "message deleted", 20*time.Second, func() bool { return e.f.Depth(t, e.queue) == 0 && e.count(t, "processed_messages") == 1 })
	if got.MessageID != id || got.Type != contracts.TypeBookingRejected {
		t.Fatalf("handler got %+v", got)
	}
	if e.count(t, "things") != 1 {
		t.Fatal("handler write was not committed")
	}
}

func TestDuplicateIsAckedWithoutHandler(t *testing.T) {
	e := setup(t)
	var calls atomic.Int32
	e.start(t, 0, func(ctx context.Context, tx pgx.Tx, env contracts.Envelope) error {
		calls.Add(1)
		return insertThing(ctx, tx)
	})
	body, _ := e.sendEnvelope(t)
	eventually(t, "first processed", 20*time.Second, func() bool { return e.count(t, "processed_messages") == 1 })
	e.send(t, body)
	eventually(t, "duplicate deleted", 20*time.Second, func() bool { return e.f.Depth(t, e.queue) == 0 })
	if calls.Load() != 1 || e.count(t, "things") != 1 {
		t.Fatalf("handler ran %d times, things=%d", calls.Load(), e.count(t, "things"))
	}
}

func TestHandlerErrorRollsBackAndRetries(t *testing.T) {
	e := setup(t)
	var calls atomic.Int32
	e.start(t, 0, func(ctx context.Context, tx pgx.Tx, env contracts.Envelope) error {
		if err := insertThing(ctx, tx); err != nil {
			return err
		}
		if calls.Add(1) == 1 {
			return errors.New("boom")
		}
		return nil
	})
	e.sendEnvelope(t)
	eventually(t, "retry succeeded", 30*time.Second, func() bool { return e.f.Depth(t, e.queue) == 0 && e.count(t, "processed_messages") == 1 })
	if calls.Load() != 2 {
		t.Fatalf("handler ran %d times, want 2", calls.Load())
	}
	if e.count(t, "things") != 1 {
		t.Fatalf("things=%d, first attempt was not rolled back", e.count(t, "things"))
	}
}

func TestPoisonMessagesLandInDLQ(t *testing.T) {
	e := setup(t)
	var calls atomic.Int32
	e.start(t, 0, func(ctx context.Context, tx pgx.Tx, env contracts.Envelope) error {
		calls.Add(1)
		return errors.New("always fails")
	})
	e.sendEnvelope(t)
	e.send(t, "not json")
	eventually(t, "both in DLQ", 60*time.Second, func() bool { return e.f.Depth(t, e.dlq) == 2 })
	if e.f.Depth(t, e.queue) != 0 {
		t.Fatal("poison messages still in the source queue")
	}
	if calls.Load() != 5 {
		t.Fatalf("handler ran %d times for the valid message, want 5 (garbage never reaches it)", calls.Load())
	}
	if e.count(t, "processed_messages") != 0 {
		t.Fatal("failed messages must not be marked processed")
	}
}

func TestShutdownFinishesInFlight(t *testing.T) {
	e := setup(t)
	started, release := make(chan struct{}), make(chan struct{})
	stop := e.start(t, 0, func(ctx context.Context, tx pgx.Tx, env contracts.Envelope) error {
		close(started)
		<-release
		return insertThing(ctx, tx)
	})
	e.sendEnvelope(t)
	select {
	case <-started:
	case <-time.After(20 * time.Second):
		t.Fatal("handler never started")
	}
	returned := make(chan struct{})
	go func() { stop(); close(returned) }()
	select {
	case <-returned:
		t.Fatal("Run returned while a handler was still running")
	case <-time.After(1500 * time.Millisecond):
	}
	close(release)
	<-returned
	if e.count(t, "things") != 1 || e.count(t, "processed_messages") != 1 {
		t.Fatal("in-flight message was not committed")
	}
	if e.f.Depth(t, e.queue) != 0 {
		t.Fatal("in-flight message was not deleted")
	}
}

func TestWorkerPoolIsBounded(t *testing.T) {
	e := setup(t)
	var cur, peak, done atomic.Int32
	var mu sync.Mutex
	e.start(t, 2, func(ctx context.Context, tx pgx.Tx, env contracts.Envelope) error {
		n := cur.Add(1)
		mu.Lock()
		if n > peak.Load() {
			peak.Store(n)
		}
		mu.Unlock()
		time.Sleep(300 * time.Millisecond)
		cur.Add(-1)
		done.Add(1)
		return nil
	})
	for i := 0; i < 6; i++ {
		e.sendEnvelope(t)
	}
	eventually(t, "all six handled", 30*time.Second, func() bool { return done.Load() == 6 })
	if peak.Load() != 2 {
		t.Fatalf("peak concurrency %d, want 2", peak.Load())
	}
}

// startWithoutDB runs a database-free consumer on a fresh queue until the test ends.
func startWithoutDB(t *testing.T, h MessageHandler) env {
	t.Helper()
	f := awstest.New(t)
	q, dlq := f.QueueWithDLQ(t, "search-index-q")
	e := env{f: f, queue: q, dlq: dlq}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { NewWithoutDB(f.SQS, q, h).Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return e
}

func TestWithoutDBDeletesAfterSuccessAndRetriesAfterError(t *testing.T) {
	var calls atomic.Int32
	e := startWithoutDB(t, func(context.Context, contracts.Envelope) error {
		if calls.Add(1) == 1 {
			return errors.New("boom")
		}
		return nil
	})
	e.sendEnvelope(t)
	eventually(t, "message deleted", 30*time.Second, func() bool { return calls.Load() == 2 && e.f.Depth(t, e.queue) == 0 })
	if e.f.Depth(t, e.dlq) != 0 {
		t.Fatal("a message that succeeded on retry is in the DLQ")
	}
}

func TestWithoutDBPoisonMessagesLandInDLQ(t *testing.T) {
	var calls atomic.Int32
	e := startWithoutDB(t, func(context.Context, contracts.Envelope) error {
		calls.Add(1)
		return errors.New("always fails")
	})
	e.sendEnvelope(t)
	e.send(t, "not json")
	eventually(t, "both in DLQ", 60*time.Second, func() bool { return e.f.Depth(t, e.dlq) == 2 })
	if calls.Load() != 5 {
		t.Fatalf("handler ran %d times, want 5", calls.Load())
	}
}
