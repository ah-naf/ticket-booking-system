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

// HandleUser is a consumer.Handler for user.registered and user.updated. Both carry the whole user, so both upsert.
// A message only wins over the stored row if it occurred later, so repeats and late arrivals change nothing.
func HandleUser(ctx context.Context, tx pgx.Tx, env contracts.Envelope) error {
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

	_, err := tx.Exec(ctx,
		`INSERT INTO user_contact (user_id, email, updated_at) VALUES ($1, $2, $3)
		 ON CONFLICT (user_id) DO UPDATE SET email = EXCLUDED.email, updated_at = EXCLUDED.updated_at
		 WHERE user_contact.updated_at < EXCLUDED.updated_at`,
		u.UserID, u.Email, env.OccurredAt)
	return err
}
