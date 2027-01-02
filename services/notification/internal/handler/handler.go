package handler

import (
	"context"
	"fmt"
	"time"

	"ticketbooking/pkg/contracts"
	"ticketbooking/services/notification/internal/mail"
	"ticketbooking/services/notification/internal/store"
)

type Handler struct {
	store  *store.Store
	mail   *mail.Sender
	webURL string
}

// New takes the public base URL of the web site, which the payment-failed email links back to.
func New(s *store.Store, m *mail.Sender, webURL string) *Handler { return &Handler{s, m, webURL} }

// Handle is the queue handler. An error leaves the message on the queue, which redelivers it and moves it to the
// dead-letter queue after 5 receives.
func (h *Handler) Handle(ctx context.Context, env contracts.Envelope) error {
	switch env.Type {
	case contracts.TypeUserRegistered, contracts.TypeUserUpdated:
		return h.store.SaveUser(ctx, env)
	case contracts.TypeBookingConfirmed:
		var b contracts.BookingConfirmed
		if err := env.Decode(&b); err != nil {
			return err
		}
		m, err := mail.BookingConfirmed(b)
		return h.notify(ctx, env.Type, b.UserID, b.BookingID, m, err)
	case contracts.TypeBookingCancelled:
		var b contracts.BookingCancelled
		if err := env.Decode(&b); err != nil {
			return err
		}
		m, err := mail.BookingCancelled(b)
		return h.notify(ctx, env.Type, b.UserID, b.BookingID, m, err)
	case contracts.TypePaymentFailed:
		var p contracts.PaymentFailed
		if err := env.Decode(&p); err != nil {
			return err
		}
		m, err := mail.PaymentFailed(p, fmt.Sprintf("%s/bookings/%d", h.webURL, p.BookingID))
		return h.notify(ctx, env.Type, p.UserID, p.BookingID, m, err)
	}
	return fmt.Errorf("unexpected message type %q", env.Type)
}

// notify sends one email per message type and booking. The dedupe key is that pair, so a repeated message sends nothing.
func (h *Handler) notify(ctx context.Context, typ, userID string, bookingID int64, m mail.Message, renderErr error) error {
	if renderErr != nil {
		return renderErr
	}
	contact, err := h.store.Contact(ctx, userID)
	if err != nil {
		return err
	}

	n := store.Notification{UserID: userID, Type: typ, To: contact.Email, DedupeKey: fmt.Sprintf("%s:%d", typ, bookingID)}
	return h.store.SendOnce(ctx, n, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return h.mail.Send(ctx, contact.Email, m)
	})
}
