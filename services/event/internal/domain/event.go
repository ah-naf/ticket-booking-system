package domain

import "time"

type Seat struct {
	Label string `json:"label"`
	Price int    `json:"price"`
}

type Event struct {
	Name     string    `json:"name"`
	Venue    string    `json:"venue"`
	City     string    `json:"city"`
	Category string    `json:"category"`
	StartsAt time.Time `json:"starts_at"`
	Seats    []Seat    `json:"seats"`
}
