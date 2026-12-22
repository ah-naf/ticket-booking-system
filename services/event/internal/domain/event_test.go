package domain

import (
	"testing"
	"time"
)

func valid() Event {
	return Event{Name: "n", Venue: "v", City: "c", Category: "k", StartsAt: time.Now().Add(time.Hour),
		Seats: []Seat{{"A1", 100}, {"A2", 100}}}
}

func TestValidate(t *testing.T) {
	if err := valid().Validate(); err != nil {
		t.Fatalf("valid event: %v", err)
	}
	cases := map[string]func(*Event){
		"no name":         func(e *Event) { e.Name = " " },
		"no venue":        func(e *Event) { e.Venue = "" },
		"no city":         func(e *Event) { e.City = "" },
		"no category":     func(e *Event) { e.Category = "" },
		"past start":      func(e *Event) { e.StartsAt = time.Now().Add(-time.Hour) },
		"zero start":      func(e *Event) { e.StartsAt = time.Time{} },
		"no seats":        func(e *Event) { e.Seats = nil },
		"empty label":     func(e *Event) { e.Seats[0].Label = "" },
		"duplicate label": func(e *Event) { e.Seats[1].Label = "A1" },
		"zero price":      func(e *Event) { e.Seats[0].Price = 0 },
		"negative price":  func(e *Event) { e.Seats[0].Price = -1 },
	}
	for name, mutate := range cases {
		e := valid()
		mutate(&e)
		if e.Validate() == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
