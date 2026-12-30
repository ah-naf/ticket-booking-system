package contracts

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 3, 1, 19, 0, 0, 0, time.UTC)

func samples() []Payload {
	return []Payload{
		&EventCreated{EventID: 1, Name: "n", VenueName: "v", City: "c", Category: "k", StartsAt: at, Seats: []Seat{{"A1", 100}}, Version: 1},
		&EventUpdated{EventID: 1, Name: "n", VenueName: "v", City: "c", Category: "k", StartsAt: at, Seats: []Seat{{"A1", 100}}, Version: 2},
		&PaymentSucceeded{PaymentID: 1, BookingID: 2, UserID: "u", Amount: 100, Currency: "usd"},
		&PaymentFailed{PaymentID: 1, BookingID: 2, UserID: "u", Reason: "declined"},
		&BookingConfirmed{BookingID: 2, UserID: "u", EventID: 1, EventName: "n", StartsAt: at, Seats: []string{"A1"}},
		&BookingCancelled{BookingID: 2, UserID: "u", EventID: 1, EventName: "n", Seats: []string{"A1"}, Reason: "r"},
		&BookingRejected{BookingID: 2, UserID: "u", EventID: 1, Reason: "r"},
		&UserRegistered{UserID: "u", Email: "a@b.c", Name: "A"},
		&UserUpdated{UserID: "u", Email: "a@b.c", Name: "A"},
	}
}

func TestRoundTrip(t *testing.T) {
	for _, p := range samples() {
		data, err := Encode(p)
		if err != nil {
			t.Fatalf("%s encode: %v", p.Type(), err)
		}
		env, err := DecodeEnvelope(data)
		if err != nil {
			t.Fatalf("%s envelope: %v", p.Type(), err)
		}
		got := reflect.New(reflect.TypeOf(p).Elem()).Interface().(Payload)
		if err := env.Decode(got); err != nil {
			t.Fatalf("%s decode: %v", p.Type(), err)
		}
		if !reflect.DeepEqual(got, p) {
			t.Errorf("%s: got %+v want %+v", p.Type(), got, p)
		}
	}
}

func TestUnknownFieldsIgnored(t *testing.T) {
	data := `{"message_id":"6f1c2f0e-8a57-4d0e-9a53-3c1f6f9d2b11","type":"booking.rejected","occurred_at":"2026-01-01T00:00:00Z","extra":1,
	"payload":{"booking_id":2,"user_id":"u","event_id":1,"reason":"r","future":true}}`
	env, err := DecodeEnvelope([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := env.Decode(&BookingRejected{}); err != nil {
		t.Fatal(err)
	}
}

func TestMissingFields(t *testing.T) {
	env := Envelope{Type: TypeBookingRejected, Payload: json.RawMessage(`{"booking_id":2,"user_id":"u","event_id":1}`)}
	if err := env.Decode(&BookingRejected{}); err == nil {
		t.Error("missing reason: want error")
	}
	if _, err := Encode(&BookingRejected{}); err == nil {
		t.Error("encode empty payload: want error")
	}
	if _, err := Encode(&EventCreated{EventID: 1, Name: "n", VenueName: "v", City: "c", Category: "k", StartsAt: at, Seats: []Seat{{"A1", 100}}}); err == nil {
		t.Error("event without version: want error")
	}
	for _, bad := range []string{
		`{"type":"x","occurred_at":"2026-01-01T00:00:00Z","payload":{}}`,
		`{"message_id":"nope","type":"x","occurred_at":"2026-01-01T00:00:00Z","payload":{}}`,
		`{"message_id":"6f1c2f0e-8a57-4d0e-9a53-3c1f6f9d2b11","occurred_at":"2026-01-01T00:00:00Z","payload":{}}`,
		`{"message_id":"6f1c2f0e-8a57-4d0e-9a53-3c1f6f9d2b11","type":"x","payload":{}}`,
		`{"message_id":"6f1c2f0e-8a57-4d0e-9a53-3c1f6f9d2b11","type":"x","occurred_at":"2026-01-01T00:00:00Z"}`,
	} {
		if _, err := DecodeEnvelope([]byte(bad)); err == nil {
			t.Errorf("want error for %s", bad)
		}
	}
}

func TestTypeMismatch(t *testing.T) {
	env := Envelope{Type: TypeUserUpdated, Payload: json.RawMessage(`{}`)}
	if err := env.Decode(&UserRegistered{}); err == nil {
		t.Error("want type mismatch error")
	}
}

func TestMaxSize(t *testing.T) {
	big := &BookingConfirmed{BookingID: 2, UserID: "u", EventID: 1, EventName: strings.Repeat("x", MaxMessageSize), StartsAt: at, Seats: []string{"A1"}}
	if _, err := Encode(big); err == nil {
		t.Error("encode: want size error")
	}
	if _, err := DecodeEnvelope(make([]byte, MaxMessageSize+1)); err == nil {
		t.Error("decode: want size error")
	}
}
