package indexer

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"ticketbooking/pkg/consumer"
	"ticketbooking/pkg/contracts"
	"ticketbooking/services/search/internal/store"
)

func Handler(s *store.Store) consumer.MessageHandler {
	return func(ctx context.Context, env contracts.Envelope) error {
		var e contracts.EventCreated
		switch env.Type {
		case contracts.TypeEventCreated:
			if err := env.Decode(&e); err != nil {
				return err
			}
		case contracts.TypeEventUpdated:
			var u contracts.EventUpdated
			if err := env.Decode(&u); err != nil {
				return err
			}
			e = contracts.EventCreated(u)
		default:
			return fmt.Errorf("unexpected message type %q", env.Type)
		}

		cheapest := slices.MinFunc(e.Seats, func(a, b contracts.Seat) int {
			return cmp.Compare(a.Price, b.Price)
		})

		_, err := s.Upsert(ctx, e.EventID, e.Version, store.Doc{
			Name:      e.Name,
			VenueName: e.VenueName,
			City:      e.City,
			Category:  e.Category,
			StartsAt:  e.StartsAt.UTC(),
			MinPrice:  cheapest.Price,
		})
		return err
	}
}
