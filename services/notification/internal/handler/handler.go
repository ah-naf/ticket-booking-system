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
	store *store.Store
	mail  *mail.Sender
}

func New(s *store.Store, m *mail.Sender) *Handler { return &Handler{s, m} }

// Handle is the queue handler. An error leaves the message on the queue, which redelivers it and moves it to the
// dead-letter queue after 5 receives.
func (h *Handler) Handle(ctx context.Context, env contracts.Envelope) error {
	switch env.Type {
	case contracts.TypeUserRegistered, contracts.TypeUserUpdated:
		return h.store.SaveUser(ctx, env)
	case contracts.TypeBookingConfirmed:
		return h.bookingConfirmed(ctx, env)
	}
	return fmt.Errorf("unexpected message type %q", env.Type)
}

func (h *Handler) bookingConfirmed(ctx context.Context, env contracts.Envelope) error {
	var b contracts.BookingConfirmed
	if err := env.Decode(&b); err != nil {
		return err
	}
	contact, err := h.store.Contact(ctx, b.UserID)
	if err != nil {
		return err
	}

	n := store.Notification{UserID: b.UserID, Type: env.Type, To: contact.Email, DedupeKey: fmt.Sprintf("%s:%d", env.Type, b.BookingID)}
	return h.store.SendOnce(ctx, n, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return h.mail.BookingConfirmed(ctx, contact.Email, b)
	})
}
