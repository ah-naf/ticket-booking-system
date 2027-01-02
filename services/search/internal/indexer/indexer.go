package indexer

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"ticketbooking/pkg/consumer"
	"ticketbooking/pkg/contracts"
	"ticketbooking/services/search/internal/store"
)

func Handler(s *store.Store) consumer.MessageHandler {
	return func(ctx context.Context, env contracts.Envelope) error {
		if env.Type != contracts.TypeEventCreated && env.Type != contracts.TypeEventUpdated {
			return fmt.Errorf("unexpected message type %q", env.Type)
		}
		var e contracts.EventCreated
		if err := json.Unmarshal(env.Payload, &e); err != nil {
			return err
		}
		if err := e.Validate(); err != nil {
			return err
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
