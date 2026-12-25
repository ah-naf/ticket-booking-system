package worker

import (
	"context"
	"log/slog"
	"ticketbooking/services/waitingroom/internal/store"
	"time"
)

type Worker struct {
	store *store.Store
	carry map[int64]int
}

func New(store *store.Store) *Worker {
	return &Worker{
		store: store,
		carry: make(map[int64]int),
	}
}

func (w *Worker) take(eventID int64, perMinute int) int64 {
	w.carry[eventID] += perMinute
	n := int64(w.carry[eventID] / 60)
	w.carry[eventID] = w.carry[eventID] % 60
	return n
}

func (w *Worker) Tick(ctx context.Context) int64 {
	events, err := w.store.Events(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "list queued events failed", "err", err)
		return 0
	}

	rates, err := w.store.Rates(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "load admission rates failed", "err", err)
		return 0
	}

	var total int64
	for _, id := range events {
		rate, ok := rates[id]
		if !ok {
			continue
		}

		n := w.take(id, rate)
		popped, remaining, err := w.store.Admit(ctx, id, n)
		if err != nil {
			slog.ErrorContext(ctx, "admit users failed", "event", id, "err", err)
			continue
		}
		total += popped
		slog.InfoContext(ctx, "Admitted users", "event", id, "popped", popped, "remaining", remaining)
	}
	return total
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.Tick(ctx)
		}
	}
}
