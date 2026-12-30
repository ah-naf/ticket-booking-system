package store

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"ticketbooking/pkg/awstest"
	"ticketbooking/pkg/contracts"
	"ticketbooking/pkg/outbox"
)

func receive(t *testing.T, f *awstest.Floci, queueURL string, n int) []string {
	t.Helper()
	var got []string
	for deadline := time.Now().Add(20 * time.Second); len(got) < n && time.Now().Before(deadline); {
		got = append(got, f.Receive(t, queueURL, 3*time.Second)...)
	}
	return got
}

func TestMessagesSurviveCrashBetweenCommitAndPublish(t *testing.T) {
	ctx := context.Background()
	f := awstest.New(t)
	created, updated := f.Topic(t, "event-created"), f.Topic(t, "event-updated")
	queues := []string{f.Queue(t, "booking-inventory-q", created, updated), f.Queue(t, "search-index-q", created, updated)}

	pool := newPool(t)
	st := New(pool)
	id, err := st.Create(ctx, newEvent())
	if err != nil {
		t.Fatal(err)
	}
	upd := newEvent()
	upd.Seats = nil
	upd.Name = "Rock Night II"
	if err := st.Update(ctx, id, upd); err != nil {
		t.Fatal(err)
	}
	// The service dies here: both changes are committed, nothing was published, no relay has run.
	for _, q := range queues {
		if n := f.Depth(t, q); n != 0 {
			t.Fatalf("queue has %d messages before the relay ran", n)
		}
	}

	// Restart: a fresh relay on the same database.
	relay := outbox.NewRelay(pool, outbox.NewSNS(f.SNS, map[string]string{"event-created": created, "event-updated": updated}), 10*time.Millisecond)
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { relay.Run(rctx); close(done) }()
	defer func() { cancel(); <-done }()

	for _, q := range queues {
		var types []string
		for _, body := range receive(t, f, q, 2) {
			env, err := contracts.DecodeEnvelope([]byte(body))
			if err != nil {
				t.Fatal(err)
			}
			var p contracts.EventCreated
			if err := json.Unmarshal(env.Payload, &p); err != nil {
				t.Fatal(err)
			}
			if p.EventID != id {
				t.Errorf("event_id %d, want %d", p.EventID, id)
			}
			types = append(types, env.Type)
		}
		slices.Sort(types)
		if !slices.Equal(types, []string{contracts.TypeEventCreated, contracts.TypeEventUpdated}) {
			t.Fatalf("queue %s got %v, want one event.created and one event.updated", q, types)
		}
	}
}
