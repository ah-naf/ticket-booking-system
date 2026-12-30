package contracts

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const MaxMessageSize = 256 * 1024 // SQS limit

type Payload interface {
	Type() string
	Validate() error
}

const (
	TypeEventCreated     = "event.created"
	TypeEventUpdated     = "event.updated"
	TypePaymentSucceeded = "payment.succeeded"
	TypePaymentFailed    = "payment.failed"
	TypeBookingConfirmed = "booking.confirmed"
	TypeBookingCancelled = "booking.cancelled"
	TypeBookingRejected  = "booking.rejected"
	TypeUserRegistered   = "user.registered"
	TypeUserUpdated      = "user.updated"
)

type Envelope struct {
	MessageID  string          `json:"message_id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

type Seat struct {
	Label string `json:"label"`
	Price int    `json:"price"`
}

type EventCreated struct {
	EventID   int64     `json:"event_id"`
	Name      string    `json:"name"`
	VenueName string    `json:"venue_name"`
	City      string    `json:"city"`
	Category  string    `json:"category"`
	StartsAt  time.Time `json:"starts_at"`
	Seats     []Seat    `json:"seats"`
	Version   int64     `json:"version"`
}

// EventUpdated is a full snapshot, so consumers upsert.
type EventUpdated EventCreated

type PaymentSucceeded struct {
	PaymentID int64  `json:"payment_id"`
	BookingID int64  `json:"booking_id"`
	UserID    string `json:"user_id"`
	Amount    int    `json:"amount"`
	Currency  string `json:"currency"`
}

type PaymentFailed struct {
	PaymentID int64  `json:"payment_id"`
	BookingID int64  `json:"booking_id"`
	UserID    string `json:"user_id"`
	Reason    string `json:"reason"`
}

type BookingConfirmed struct {
	BookingID int64     `json:"booking_id"`
	UserID    string    `json:"user_id"`
	EventID   int64     `json:"event_id"`
	EventName string    `json:"event_name"`
	StartsAt  time.Time `json:"starts_at"`
	Seats     []string  `json:"seats"`
}

type BookingCancelled struct {
	BookingID int64    `json:"booking_id"`
	UserID    string   `json:"user_id"`
	EventID   int64    `json:"event_id"`
	EventName string   `json:"event_name"`
	Seats     []string `json:"seats"`
	Reason    string   `json:"reason"`
}

type BookingRejected struct {
	BookingID int64  `json:"booking_id"`
	UserID    string `json:"user_id"`
	EventID   int64  `json:"event_id"`
	Reason    string `json:"reason"`
}

type UserRegistered struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
}

type UserUpdated UserRegistered

func Encode(p Payload) ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(Envelope{
		MessageID:  uuid.NewString(),
		Type:       p.Type(),
		OccurredAt: time.Now().UTC(),
		Payload:    raw,
	})
	if err != nil {
		return nil, err
	}
	if len(data) > MaxMessageSize {
		return nil, fmt.Errorf("message is %d bytes, max %d", len(data), MaxMessageSize)
	}
	return data, nil
}

func DecodeEnvelope(data []byte) (Envelope, error) {
	var e Envelope
	if len(data) > MaxMessageSize {
		return e, fmt.Errorf("message is %d bytes, max %d", len(data), MaxMessageSize)
	}
	if err := json.Unmarshal(data, &e); err != nil {
		return e, err
	}
	if _, err := uuid.Parse(e.MessageID); err != nil {
		return e, errors.New("message_id must be a UUID")
	}
	if e.Type == "" || e.OccurredAt.IsZero() || len(e.Payload) == 0 {
		return e, errors.New("type, occurred_at and payload are required")
	}
	return e, nil
}

func (e Envelope) Decode(p Payload) error {
	if e.Type != p.Type() {
		return fmt.Errorf("message type %q, want %q", e.Type, p.Type())
	}
	if err := json.Unmarshal(e.Payload, p); err != nil {
		return err
	}
	return p.Validate()
}

func (EventCreated) Type() string     { return TypeEventCreated }
func (EventUpdated) Type() string     { return TypeEventUpdated }
func (PaymentSucceeded) Type() string { return TypePaymentSucceeded }
func (PaymentFailed) Type() string    { return TypePaymentFailed }
func (BookingConfirmed) Type() string { return TypeBookingConfirmed }
func (BookingCancelled) Type() string { return TypeBookingCancelled }
func (BookingRejected) Type() string  { return TypeBookingRejected }
func (UserRegistered) Type() string   { return TypeUserRegistered }
func (UserUpdated) Type() string      { return TypeUserUpdated }

var errRequired = errors.New("required field missing")

func missing(ok ...bool) error {
	for _, v := range ok {
		if !v {
			return errRequired
		}
	}
	return nil
}

func (p EventCreated) Validate() error {
	if len(p.Seats) == 0 {
		return errRequired
	}
	for _, s := range p.Seats {
		if s.Label == "" {
			return errRequired
		}
	}
	return missing(p.EventID != 0, p.Name != "", p.VenueName != "", p.City != "", p.Category != "", !p.StartsAt.IsZero(), p.Version > 0)
}

func (p EventUpdated) Validate() error { return EventCreated(p).Validate() }

func (p PaymentSucceeded) Validate() error {
	return missing(p.PaymentID != 0, p.BookingID != 0, p.UserID != "", p.Amount != 0, p.Currency != "")
}

func (p PaymentFailed) Validate() error {
	return missing(p.PaymentID != 0, p.BookingID != 0, p.UserID != "", p.Reason != "")
}

func (p BookingConfirmed) Validate() error {
	return missing(p.BookingID != 0, p.UserID != "", p.EventID != 0, p.EventName != "", !p.StartsAt.IsZero(), len(p.Seats) > 0)
}

func (p BookingCancelled) Validate() error {
	return missing(p.BookingID != 0, p.UserID != "", p.EventID != 0, p.EventName != "", len(p.Seats) > 0, p.Reason != "")
}

func (p BookingRejected) Validate() error {
	return missing(p.BookingID != 0, p.UserID != "", p.EventID != 0, p.Reason != "")
}

func (p UserRegistered) Validate() error {
	return missing(p.UserID != "", p.Email != "", p.Name != "")
}

func (p UserUpdated) Validate() error { return UserRegistered(p).Validate() }
