package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Seat struct {
	Label string `json:"label"`
	Price int    `json:"price"`
}

type Event struct {
	ID       int64     `json:"id,omitempty"`
	Name     string    `json:"name"`
	Venue    string    `json:"venue"`
	City     string    `json:"city"`
	Category string    `json:"category"`
	StartsAt time.Time `json:"starts_at"`
	Seats    []Seat    `json:"seats"`

	UpdatedAt time.Time `json:"updated_at"`
}

// Summary is the denormalized view of an event that the search index needs.
type Summary struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	VenueName string    `json:"venue_name"`
	City      string    `json:"city"`
	Category  string    `json:"category"`
	StartsAt  time.Time `json:"starts_at"`
	MinPrice  int       `json:"min_price"`
}

// ValidateDetails checks everything except the seats. Venue, city and category are required because
// event.created consumers need them.
func (e Event) ValidateDetails() error {
	switch {
	case strings.TrimSpace(e.Name) == "":
		return errors.New("name is required")
	case strings.TrimSpace(e.Venue) == "" || strings.TrimSpace(e.City) == "" || strings.TrimSpace(e.Category) == "":
		return errors.New("venue, city and category are required")
	case !e.StartsAt.After(time.Now()):
		return errors.New("starts_at must be in the future")
	}
	return nil
}

// Validate returns the first rule the event breaks.
func (e Event) Validate() error {
	if err := e.ValidateDetails(); err != nil {
		return err
	}
	switch {
	case len(e.Seats) == 0:
		return errors.New("at least one seat is required")
	}
	seen := map[string]bool{}
	for _, s := range e.Seats {
		switch {
		case strings.TrimSpace(s.Label) == "":
			return errors.New("seat label is required")
		case seen[s.Label]:
			return fmt.Errorf("duplicate seat label %q", s.Label)
		case s.Price <= 0:
			return fmt.Errorf("seat %q price must be above zero", s.Label)
		}
		seen[s.Label] = true
	}
	return nil
}
