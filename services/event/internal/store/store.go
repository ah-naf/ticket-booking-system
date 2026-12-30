package store

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ticketbooking/pkg/contracts"
	"ticketbooking/pkg/outbox"
	"ticketbooking/services/event/internal/domain"
)

//go:embed migrations/*.sql
var embedded embed.FS

func Migrations() fs.FS {
	m, _ := fs.Sub(embedded, "migrations")
	return m
}

var ErrNotFound = errors.New("event not found")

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
	if err := enqueue(ctx, tx, "event-created", id, 1, e); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func (s *Store) Get(ctx context.Context, id int64) (domain.Event, error) {
	e := domain.Event{ID: id}
	err := s.pool.QueryRow(ctx,
		`SELECT e.name, v.name, v.city, e.category, e.starts_at, e.updated_at
		 FROM events e JOIN venues v ON v.id = e.venue_id WHERE e.id = $1`, id).
		Scan(&e.Name, &e.Venue, &e.City, &e.Category, &e.StartsAt, &e.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	if err != nil {
		return e, err
	}
	e.StartsAt, e.UpdatedAt = e.StartsAt.UTC(), e.UpdatedAt.UTC()
	rows, err := s.pool.Query(ctx, `SELECT label, price FROM seat_layout WHERE event_id = $1 ORDER BY id`, id)
	if err != nil {
		return e, err
	}
	defer rows.Close()
	e.Seats = []domain.Seat{}
	for rows.Next() {
		var seat domain.Seat
		if err := rows.Scan(&seat.Label, &seat.Price); err != nil {
			return e, err
		}
		e.Seats = append(e.Seats, seat)
	}
	return e, rows.Err()
}

// enqueue writes the event snapshot to the outbox in tx, so it commits or rolls back with the change.
func enqueue(ctx context.Context, tx pgx.Tx, topic string, id, version int64, e domain.Event) error {
	seats := make([]contracts.Seat, len(e.Seats))
	for i, s := range e.Seats {
		seats[i] = contracts.Seat{Label: s.Label, Price: s.Price}
	}
	p := contracts.EventCreated{EventID: id, Name: e.Name, VenueName: e.Venue, City: e.City, Category: e.Category,
		StartsAt: e.StartsAt.UTC(), Seats: seats, Version: version}
	var msg contracts.Payload = p
	if topic == "event-updated" {
		msg = contracts.EventUpdated(p)
	}
	data, err := contracts.Encode(msg)
	if err != nil {
		return err
	}
	return outbox.Insert(ctx, tx, topic, strconv.FormatInt(id, 10), data)
}

// Update changes the event details, not the seats. It returns ErrNotFound for an unknown id.
func (s *Store) Update(ctx context.Context, id int64, e domain.Event) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var venueID, version int64
	err = tx.QueryRow(ctx,
		`INSERT INTO venues (name, city) VALUES ($1, $2)
		 ON CONFLICT (name, city) DO UPDATE SET name = EXCLUDED.name RETURNING id`,
		e.Venue, e.City).Scan(&venueID)
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx,
		`UPDATE events SET name = $2, venue_id = $3, category = $4, starts_at = $5, updated_at = now(), version = version + 1 WHERE id = $1 RETURNING version`,
		id, e.Name, venueID, e.Category, e.StartsAt).Scan(&version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	rows, err := tx.Query(ctx, `SELECT label, price FROM seat_layout WHERE event_id = $1 ORDER BY id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	e.Seats = nil
	for rows.Next() {
		var seat domain.Seat
		if err := rows.Scan(&seat.Label, &seat.Price); err != nil {
			return err
		}
		e.Seats = append(e.Seats, seat)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	if err := enqueue(ctx, tx, "event-updated", id, version, e); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// List returns up to limit summaries with id above afterID, ordered by id. more is true when another page follows.
func (s *Store) List(ctx context.Context, afterID int64, limit int) (items []domain.Summary, more bool, err error) {
	rows, err := s.pool.Query(ctx,
		`SELECT e.id, e.name, v.name, v.city, e.category, e.starts_at,
		        COALESCE((SELECT min(price) FROM seat_layout WHERE event_id = e.id), 0)
		 FROM events e JOIN venues v ON v.id = e.venue_id
		 WHERE e.id > $1 ORDER BY e.id LIMIT $2`, afterID, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items = []domain.Summary{}
	for rows.Next() {
		var it domain.Summary
		if err := rows.Scan(&it.ID, &it.Name, &it.VenueName, &it.City, &it.Category, &it.StartsAt, &it.MinPrice); err != nil {
			return nil, false, err
		}
		it.StartsAt = it.StartsAt.UTC()
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(items) > limit {
		return items[:limit], true, nil
	}
	return items, false, nil
}
