package handler

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5/pgxpool"

	"ticketbooking/pkg/awstest"
	"ticketbooking/pkg/consumer"
	"ticketbooking/pkg/contracts"
	"ticketbooking/pkg/db/dbtest"
	"ticketbooking/services/notification/internal/mail"
	"ticketbooking/services/notification/internal/store"
)

const (
	from   = "tickets@example.com"
	webURL = "http://shop.test"
)

type env struct {
	f    *awstest.Floci
	pool *pgxpool.Pool
	h    *Handler
}

func setup(t *testing.T) env {
	t.Helper()
	f := awstest.New(t)
	f.VerifyEmail(t, from)
	pool := dbtest.New(t, "notification", store.Migrations())
	return env{f, pool, New(store.New(pool), mail.New(f.SES, from), webURL)}
}

func (e env) addContact(t *testing.T, userID, email string) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO user_contact (user_id, email, updated_at) VALUES ($1, $2, now())`, userID, email); err != nil {
		t.Fatal(err)
	}
}

func confirmed(bookingID int64) contracts.BookingConfirmed {
	return contracts.BookingConfirmed{BookingID: bookingID, UserID: "u1", EventID: 7, EventName: "Rock <Night> & Co",
		StartsAt: time.Date(2030, 3, 1, 19, 0, 0, 0, time.UTC), Seats: []string{"A1", "A2"}}
}

func cancelled(bookingID int64) contracts.BookingCancelled {
	return contracts.BookingCancelled{BookingID: bookingID, UserID: "u1", EventID: 7, EventName: "Rock <Night> & Co",
		Seats: []string{"A1", "A2"}, Reason: "payment_failed"}
}

func paymentFailed(bookingID int64) contracts.PaymentFailed {
	return contracts.PaymentFailed{PaymentID: 5, BookingID: bookingID, UserID: "u1", Reason: "card declined"}
}

// emailCases are the message types that send an email, each with what its email must contain.
var emailCases = []struct {
	name    string
	payload func(bookingID int64) contracts.Payload
	subject string
	text    []string
	htmlHas []string
	htmlNot []string
}{
	{
		name:    "booking.confirmed",
		payload: func(id int64) contracts.Payload { return confirmed(id) },
		subject: "Your tickets for Rock <Night> & Co",
		text:    []string{"Rock <Night> & Co", "Fri 1 Mar 2030, 19:00 UTC", "A1, A2", "42"},
		htmlHas: []string{"Rock &lt;Night&gt; &amp; Co"},
		htmlNot: []string{"<Night>"},
	},
	{
		name:    "booking.cancelled",
		payload: func(id int64) contracts.Payload { return cancelled(id) },
		subject: "Your booking for Rock <Night> & Co was cancelled",
		text:    []string{"Rock <Night> & Co", "A1, A2", "42", "payment failed"},
		htmlHas: []string{"Rock &lt;Night&gt; &amp; Co"},
		htmlNot: []string{"<Night>"},
	},
	{
		name:    "payment.failed",
		payload: func(id int64) contracts.Payload { return paymentFailed(id) },
		subject: "Your payment failed",
		text:    []string{"card declined", "42", webURL + "/bookings/42"},
		htmlHas: []string{`href="` + webURL + `/bookings/42"`, "card declined"},
	},
}

func encode(t *testing.T, p contracts.Payload) []byte {
	t.Helper()
	data, err := contracts.Encode(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func message(t *testing.T, p contracts.Payload) contracts.Envelope {
	t.Helper()
	m, err := contracts.DecodeEnvelope(encode(t, p))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

type row struct {
	Status   string
	Attempts int
	LastErr  string
}

func (e env) notifications(t *testing.T) []row {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT status, attempts, coalesce(last_error, '') FROM notification ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.Status, &r.Attempts, &r.LastErr); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestEachTypeSendsItsEmail(t *testing.T) {
	for _, c := range emailCases {
		t.Run(c.name, func(t *testing.T) {
			e := setup(t)
			e.addContact(t, "u1", "ada@example.com")

			if err := e.h.Handle(context.Background(), message(t, c.payload(42))); err != nil {
				t.Fatal(err)
			}

			mails := e.f.SentEmails(t)
			if len(mails) != 1 {
				t.Fatalf("emails = %+v", mails)
			}
			m := mails[0]
			if m.From != from || len(m.To) != 1 || m.To[0] != "ada@example.com" || m.Subject != c.subject {
				t.Fatalf("email = %+v", m)
			}
			for _, want := range c.text {
				if !strings.Contains(m.Text, want) {
					t.Errorf("text part lacks %q: %s", want, m.Text)
				}
			}
			for _, want := range c.htmlHas {
				if !strings.Contains(m.HTML, want) {
					t.Errorf("html part lacks %q: %s", want, m.HTML)
				}
			}
			for _, bad := range c.htmlNot {
				if strings.Contains(m.HTML, bad) {
					t.Errorf("html part has unescaped %q: %s", bad, m.HTML)
				}
			}
			if got := e.notifications(t); len(got) != 1 || got[0] != (row{Status: "sent", Attempts: 1}) {
				t.Fatalf("notifications = %+v", got)
			}
		})
	}
}

func TestDuplicateMessagesSendOneEmail(t *testing.T) {
	for _, c := range emailCases {
		t.Run(c.name, func(t *testing.T) {
			e := setup(t)
			e.addContact(t, "u1", "ada@example.com")
			first := message(t, c.payload(42))

			for _, m := range []contracts.Envelope{first, first, message(t, c.payload(42))} {
				if err := e.h.Handle(context.Background(), m); err != nil {
					t.Fatal(err)
				}
			}

			if n := len(e.f.SentEmails(t)); n != 1 {
				t.Fatalf("emails sent = %d, want 1", n)
			}
			if got := e.notifications(t); len(got) != 1 || got[0].Attempts != 1 {
				t.Fatalf("notifications = %+v", got)
			}
		})
	}
}

func TestDifferentTypesForOneBookingEachSend(t *testing.T) {
	e := setup(t)
	e.addContact(t, "u1", "ada@example.com")

	for _, c := range emailCases {
		if err := e.h.Handle(context.Background(), message(t, c.payload(42))); err != nil {
			t.Fatal(err)
		}
	}

	if n := len(e.f.SentEmails(t)); n != len(emailCases) {
		t.Fatalf("emails sent = %d, want %d", n, len(emailCases))
	}
	if got := e.notifications(t); len(got) != len(emailCases) {
		t.Fatalf("notifications = %+v", got)
	}
}

func TestConcurrentDuplicatesSendOneEmail(t *testing.T) {
	e := setup(t)
	e.addContact(t, "u1", "ada@example.com")

	errs := make(chan error, 5)
	for range 5 {
		go func() { errs <- e.h.Handle(context.Background(), message(t, confirmed(42))) }()
	}
	for range 5 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}

	if n := len(e.f.SentEmails(t)); n != 1 {
		t.Fatalf("emails sent = %d, want 1", n)
	}
}

func TestMissingContactFailsWithoutSending(t *testing.T) {
	for _, c := range emailCases {
		t.Run(c.name, func(t *testing.T) {
			e := setup(t)

			if err := e.h.Handle(context.Background(), message(t, c.payload(42))); err == nil {
				t.Fatal("want an error so the queue retries")
			}
			if n := len(e.f.SentEmails(t)); n != 0 {
				t.Fatalf("emails sent = %d, want 0", n)
			}
			if got := e.notifications(t); len(got) != 0 {
				t.Fatalf("notifications = %+v, want none", got)
			}
		})
	}
}

func TestProviderErrorMarksFailedAndRetrySucceeds(t *testing.T) {
	for _, c := range emailCases {
		t.Run(c.name, func(t *testing.T) {
			e := setup(t)
			e.addContact(t, "u1", "ada@example.com")
			broken := New(store.New(e.pool), mail.New(e.f.SES, "unverified@example.com"), webURL)
			m := message(t, c.payload(42))

			if err := broken.Handle(context.Background(), m); err == nil {
				t.Fatal("want the provider error returned so the queue retries")
			}
			got := e.notifications(t)
			if len(got) != 1 || got[0].Status != "failed" || got[0].Attempts != 1 || got[0].LastErr == "" {
				t.Fatalf("notifications = %+v", got)
			}

			if err := e.h.Handle(context.Background(), m); err != nil {
				t.Fatal(err)
			}
			got = e.notifications(t)
			if len(got) != 1 || got[0] != (row{Status: "sent", Attempts: 2}) {
				t.Fatalf("notifications after retry = %+v", got)
			}
			if n := len(e.f.SentEmails(t)); n != 1 {
				t.Fatalf("emails sent = %d, want 1", n)
			}
		})
	}
}

func TestUserEventsFeedTheContactStore(t *testing.T) {
	e := setup(t)
	if err := e.h.Handle(context.Background(), message(t, contracts.UserRegistered{UserID: "u1", Email: "ada@example.com", Name: "Ada"})); err != nil {
		t.Fatal(err)
	}
	c, err := store.New(e.pool).Contact(context.Background(), "u1")
	if err != nil || c.Email != "ada@example.com" {
		t.Fatalf("contact = %+v, err %v", c, err)
	}
}

func TestOtherMessageTypesAreRejected(t *testing.T) {
	e := setup(t)
	if err := e.h.Handle(context.Background(), message(t, contracts.BookingRejected{BookingID: 1, UserID: "u1", EventID: 1, Reason: "x"})); err == nil {
		t.Fatal("want an error for a type this service does not handle yet")
	}
}

func TestQueueDeliversEmailAndDeadLettersMissingContact(t *testing.T) {
	e := setup(t)
	e.addContact(t, "u1", "ada@example.com")
	queue, dlq := e.f.QueueWithDLQ(t, "notification-q")
	send := func(p contracts.Payload) {
		t.Helper()
		if _, err := e.f.SQS.SendMessage(context.Background(), &sqs.SendMessageInput{QueueUrl: aws.String(queue), MessageBody: aws.String(string(encode(t, p)))}); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		consumer.NewWithoutDB(e.f.SQS, queue, e.h.Handle).Run(ctx)
		close(done)
	}()
	t.Cleanup(func() { cancel(); <-done })

	orphan := confirmed(43)
	orphan.UserID = "nobody"
	send(confirmed(42))
	send(orphan)

	var mails []awstest.Email
	for deadline := time.Now().Add(20 * time.Second); len(mails) == 0 && time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		mails = e.f.SentEmails(t)
	}
	if len(mails) != 1 || mails[0].To[0] != "ada@example.com" {
		t.Fatalf("emails = %+v", mails)
	}

	dead := e.f.Receive(t, dlq, 40*time.Second)
	if len(dead) != 1 || !strings.Contains(dead[0], `"booking_id":43`) {
		t.Fatalf("dead-letter queue = %v", dead)
	}
	if n := len(e.f.SentEmails(t)); n != 1 {
		t.Fatalf("emails sent = %d, want 1", n)
	}
}
