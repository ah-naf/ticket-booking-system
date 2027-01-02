package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ticketbooking/pkg/contracts"
)

//go:embed migrations/*.sql
var embedded embed.FS

func Migrations() fs.FS {
	m, _ := fs.Sub(embedded, "migrations")
	return m
}

var ErrNotFound = errors.New("contact not found")

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool} }

type Contact struct {
	UserID    string
	Email     string
	Phone     string
	Channels  []string
	UpdatedAt time.Time
}

// Contact returns the stored contact details for a user, or ErrNotFound.
func (s *Store) Contact(ctx context.Context, userID string) (Contact, error) {
	c := Contact{UserID: userID}
	err := s.pool.QueryRow(ctx,
		`SELECT email, coalesce(phone, ''), channels, updated_at FROM user_contact WHERE user_id = $1`,
		userID).Scan(&c.Email, &c.Phone, &c.Channels, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	return c, err
}

// SaveUser handles user.registered and user.updated. Both carry the whole user, so both upsert.
// A message only wins over the stored row if it occurred later, so repeats and late arrivals change nothing.
func (s *Store) SaveUser(ctx context.Context, env contracts.Envelope) error {
	if env.Type != contracts.TypeUserRegistered && env.Type != contracts.TypeUserUpdated {
		return fmt.Errorf("unexpected message type %q", env.Type)
	}
	var u contracts.UserRegistered
	if err := json.Unmarshal(env.Payload, &u); err != nil {
		return err
	}
	if err := u.Validate(); err != nil {
		return err
	}

	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_contact (user_id, email, updated_at) VALUES ($1, $2, $3)
		 ON CONFLICT (user_id) DO UPDATE SET email = EXCLUDED.email, updated_at = EXCLUDED.updated_at
		 WHERE user_contact.updated_at < EXCLUDED.updated_at`,
		u.UserID, u.Email, env.OccurredAt)
	return err
}

type Notification struct{ UserID, Type, To, DedupeKey string }

// SendOnce calls send at most once successfully per DedupeKey and records the outcome. The row stays locked while
// send runs, so concurrent duplicates wait and then see "sent". A failed send is recorded and returned, and the next
// call for the same key tries again. ponytail: a crash between a successful send and the commit sends again on retry.
func (s *Store) SendOnce(ctx context.Context, n Notification, send func(context.Context) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx,
		`INSERT INTO notification (user_id, type, to_address, dedupe_key) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (dedupe_key) DO UPDATE SET to_address = EXCLUDED.to_address RETURNING status`,
		n.UserID, n.Type, n.To, n.DedupeKey).Scan(&status)
	if err != nil {
		return err
	}
	if status == "sent" {
		return nil
	}

	sendErr := send(ctx)
	status, lastErr := "sent", ""
	if sendErr != nil {
		status, lastErr = "failed", sendErr.Error()
	}
	_, err = tx.Exec(ctx,
		`UPDATE notification SET status = $2, attempts = attempts + 1, last_error = nullif($3, ''),
		 sent_at = CASE WHEN $2 = 'sent' THEN now() END, updated_at = now() WHERE dedupe_key = $1`,
		n.DedupeKey, status, lastErr)
	if err == nil {
		err = tx.Commit(ctx)
	}
	return errors.Join(sendErr, err)
}
