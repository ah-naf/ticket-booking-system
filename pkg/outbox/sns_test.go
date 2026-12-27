package outbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"

	"ticketbooking/pkg/awstest"
)

func TestChunks(t *testing.T) {
	row := func(size int) Row { return Row{Payload: make([]byte, size)} }
	cases := []struct {
		name string
		rows []Row
		want []int // rows per chunk
	}{
		{"empty", nil, nil},
		{"count limit", []Row{row(1), row(1), row(1), row(1), row(1)}, []int{2, 2, 1}},
		{"byte limit", []Row{row(60), row(60), row(60)}, []int{1, 1, 1}},
		{"byte limit fits two", []Row{row(40), row(40), row(40)}, []int{2, 1}},
		{"one row over the limit still goes alone", []Row{row(500)}, []int{1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []int
			for _, ch := range chunks(c.rows, 2, 100) {
				got = append(got, len(ch))
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("got %v, want %v", got, c.want)
				}
			}
		})
	}
}

// lostAck delivers the rows, then reports an error as if the process died before it could mark them published.
type lostAck struct{ inner Publisher }

func (l lostAck) Publish(ctx context.Context, rows []Row) ([]int64, error) {
	if _, err := l.inner.Publish(ctx, rows); err != nil {
		return nil, err
	}
	return nil, errors.New("crashed before marking")
}

func TestDeliversToQueuesExactlyAsWritten(t *testing.T) {
	f := awstest.New(t)
	std, fifo := f.Topic(t, "event-created"), f.Topic(t, "booking-rejected.fifo")
	stdQ, fifoQ := f.Queue(t, "search-index-q", std), f.Queue(t, "payment-refunds-q.fifo", fifo)
	pool := newPool(t)
	insertRows(t, pool, "event-created", 1)
	insertRows(t, pool, "booking-rejected", 1)
	pub := NewSNS(f.SNS, map[string]string{"event-created": std, "booking-rejected": fifo})
	if n, err := NewRelay(pool, pub, 0).Once(context.Background()); err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var want []string
	pool.QueryRow(context.Background(), `SELECT array_agg(payload ORDER BY id) FROM outbox`).Scan(&want)
	for i, q := range []string{stdQ, fifoQ} {
		got := f.Receive(t, q, 10*time.Second)
		if len(got) != 1 || got[0] != want[i] {
			t.Fatalf("queue %d got %v, want %q", i, got, want[i])
		}
	}
}

func TestCrashAfterPublishSendsAgain(t *testing.T) {
	f := awstest.New(t)
	topic := f.Topic(t, "event-created")
	q := f.Queue(t, "search-index-q", topic)
	pool := newPool(t)
	insertRows(t, pool, "event-created", 1)
	real := NewSNS(f.SNS, map[string]string{"event-created": topic})
	ctx := context.Background()
	if _, err := NewRelay(pool, lostAck{real}, 0).Once(ctx); err == nil {
		t.Fatal("want the simulated crash")
	}
	if _, pending := counts(t, pool); pending != 1 {
		t.Fatalf("pending %d, want 1", pending)
	}
	if n, err := NewRelay(pool, real, 0).Once(ctx); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var got []string
	for len(got) < 2 {
		more := f.Receive(t, q, 3*time.Second)
		if len(more) == 0 {
			break
		}
		got = append(got, more...)
	}
	if len(got) != 2 || got[0] != got[1] {
		t.Fatalf("want the same message twice, got %d: %v", len(got), got)
	}
}

func TestSNSDownThenUp(t *testing.T) {
	f := awstest.New(t)
	topic := f.Topic(t, "event-created")
	q := f.Queue(t, "search-index-q", topic)
	pool := newPool(t)
	insertRows(t, pool, "event-created", 2)
	arns := map[string]string{"event-created": topic}
	ctx := context.Background()

	dead := sns.NewFromConfig(f.Config, func(o *sns.Options) { o.BaseEndpoint = aws.String("http://127.0.0.1:1") })
	if _, err := NewRelay(pool, NewSNS(dead, arns), 0).Once(ctx); err == nil {
		t.Fatal("want error while SNS is down")
	}
	if done, pending := counts(t, pool); done != 0 || pending != 2 {
		t.Fatalf("while down: published %d pending %d", done, pending)
	}
	if n, err := NewRelay(pool, NewSNS(f.SNS, arns), 0).Once(ctx); err != nil || n != 2 {
		t.Fatalf("after recovery n=%d err=%v", n, err)
	}
	if got := f.Receive(t, q, 10*time.Second); len(got) != 2 {
		t.Fatalf("queue got %d messages, want 2", len(got))
	}
}

func TestUnknownTopicStaysPending(t *testing.T) {
	f := awstest.New(t)
	pool := newPool(t)
	insertRows(t, pool, "event-created", 1)
	n, err := NewRelay(pool, NewSNS(f.SNS, map[string]string{}), 0).Once(context.Background())
	if err == nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if _, pending := counts(t, pool); pending != 1 {
		t.Fatalf("pending %d, want 1", pending)
	}
}
