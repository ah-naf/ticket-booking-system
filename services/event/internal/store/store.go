package store

import (
	"context"
	"embed"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"

	"ticketbooking/services/event/internal/domain"
)

//go:embed migrations/*.sql
var embedded embed.FS

func Migrations() fs.FS {
	m, _ := fs.Sub(embedded, "migrations")
	return m
}

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool} }

// Create saves the venue, event and seats in one transaction and returns the event id.
func (s *Store) Create(ctx context.Context, e domain.Event) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var venueID, id int64
	err = tx.QueryRow(ctx,
		`INSERT INTO venues (name, city) VALUES ($1, $2)
		 ON CONFLICT (name, city) DO UPDATE SET name = EXCLUDED.name RETURNING id`,
		e.Venue, e.City).Scan(&venueID)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO events (name, venue_id, category, starts_at) VALUES ($1, $2, $3, $4) RETURNING id`,
		e.Name, venueID, e.Category, e.StartsAt).Scan(&id)
	if err != nil {
		return 0, err
	}
	for _, seat := range e.Seats {
		if _, err := tx.Exec(ctx,
			`INSERT INTO seat_layout (event_id, label, price) VALUES ($1, $2, $3)`,
			id, seat.Label, seat.Price); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit(ctx)
}
