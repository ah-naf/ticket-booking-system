package indexer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"ticketbooking/pkg/awstest"
	"ticketbooking/pkg/consumer"
	"ticketbooking/pkg/contracts"
	"ticketbooking/pkg/opensearchtest"
	"ticketbooking/services/search/internal/store"
)

var startsAt = time.Date(2030, 3, 1, 19, 0, 0, 0, time.UTC)

func event(id, version int64, name string) contracts.EventCreated {
	return contracts.EventCreated{
		EventID: id, Version: version, Name: name, VenueName: "City Arena", City: "Dhaka", Category: "concert", StartsAt: startsAt,
		Seats: []contracts.Seat{{Label: "A1", Price: 5000}, {Label: "A2", Price: 2000}, {Label: "A3", Price: 8000}},
	}
}

func encode(t *testing.T, p contracts.Payload) string {
	t.Helper()
	b, err := contracts.Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// newStore returns a Store on the shared node with an empty index.
func newStore(t *testing.T) *store.Store {
	t.Helper()
	url := opensearchtest.URL(t)
	req, err := http.NewRequest(http.MethodDelete, url+"/events_v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	s := store.New(url)
	if err := s.Setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func run(t *testing.T, f *awstest.Floci, queue string, s *store.Store) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { consumer.NewWithoutDB(f.SQS, queue, Handler(s)).Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

func eventually(t *testing.T, what string, within time.Duration, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func search(t *testing.T, s *store.Store, q string) []store.Summary {
	t.Helper()
	got, err := s.Search(context.Background(), store.Params{Q: q, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// apply runs the handler directly, so the order of messages is exact.
func apply(t *testing.T, s *store.Store, body string) error {
	t.Helper()
	env, err := contracts.DecodeEnvelope([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return Handler(s)(context.Background(), env)
}

func TestPublishedEventIsSearchableWithin5Seconds(t *testing.T) {
	s := newStore(t)
	f := awstest.New(t)
	created, updated := f.Topic(t, "event-created"), f.Topic(t, "event-updated")
	run(t, f, f.Queue(t, "search-index-q", created, updated), s)

	publish := func(topic, body string) {
		if _, err := f.SNS.Publish(context.Background(), &sns.PublishInput{TopicArn: aws.String(topic), Message: aws.String(body)}); err != nil {
			t.Fatal(err)
		}
	}

	publish(created, encode(t, event(1, 1, "Coldplay Live")))
	eventually(t, "created event in search", 5*time.Second, func() bool { return len(search(t, s, "coldplay")) == 1 })
	want := store.Summary{ID: 1, Name: "Coldplay Live", VenueName: "City Arena", City: "Dhaka", StartsAt: startsAt, MinPrice: 2000}
	if got := search(t, s, "coldplay")[0]; got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}

	publish(updated, encode(t, contracts.EventUpdated(event(1, 2, "Rock Night"))))
	eventually(t, "updated name in search", 5*time.Second, func() bool { return len(search(t, s, "rock")) == 1 })
	if n := len(search(t, s, "coldplay")); n != 0 {
		t.Errorf("old name still found %d times", n)
	}
}

func TestDuplicateAndOutOfOrderKeepTheNewestVersion(t *testing.T) {
	s := newStore(t)
	v1 := encode(t, event(1, 1, "First"))
	v2 := encode(t, contracts.EventUpdated(event(1, 2, "Second")))
	v3 := encode(t, contracts.EventUpdated(event(1, 3, "Third")))
	for _, body := range []string{v1, v3, v2, v3, v1} {
		if err := apply(t, s, body); err != nil {
			t.Fatalf("stale and repeated messages must be acknowledged, got %v", err)
		}
	}
	eventually(t, "newest version only", 5*time.Second, func() bool {
		got := search(t, s, "")
		return len(got) == 1 && got[0].Name == "Third"
	})
}

func TestMessagesThatCannotBeIndexedAreRejected(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer srv.Close()
	s := store.New(srv.URL)
	const head = `{"message_id":"9bfed019-ef46-4205-a5b8-1c0004e70288","occurred_at":"2030-01-01T00:00:00Z",`
	for name, body := range map[string]string{
		"wrong type":            head + `"type":"booking.rejected","payload":{}}`,
		"created without seats": head + `"type":"event.created","payload":{"event_id":1,"name":"x","venue_name":"v","city":"c","category":"k","starts_at":"2030-01-01T00:00:00Z","version":1}}`,
		"updated without name":  head + `"type":"event.updated","payload":{"event_id":1}}`,
		"payload is a string":   head + `"type":"event.created","payload":"x"}`,
	} {
		if err := apply(t, s, body); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if calls != 0 {
		t.Errorf("%d requests reached OpenSearch, want 0", calls)
	}
}

func TestOpenSearchFailureIsAnError(t *testing.T) {
	if err := apply(t, store.New("http://127.0.0.1:1"), encode(t, event(1, 1, "x"))); err == nil {
		t.Error("want error so the message is retried")
	}
}

func TestMalformedMessageGoesToDLQAndTheNextOneIsIndexed(t *testing.T) {
	s := newStore(t)
	f := awstest.New(t)
	queue, dlq := f.QueueWithDLQ(t, "search-index-q")
	send := func(body string) {
		if _, err := f.SQS.SendMessage(context.Background(), &sqs.SendMessageInput{QueueUrl: aws.String(queue), MessageBody: aws.String(body)}); err != nil {
			t.Fatal(err)
		}
	}
	send("not json")
	run(t, f, queue, s)
	send(encode(t, event(2, 1, "Comedy Evening")))
	eventually(t, "good message indexed", 10*time.Second, func() bool { return len(search(t, s, "comedy")) == 1 })
	eventually(t, "bad message in DLQ", 60*time.Second, func() bool { return f.Depth(t, dlq) == 1 && f.Depth(t, queue) == 0 })
}
