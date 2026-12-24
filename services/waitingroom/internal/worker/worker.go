package worker

import (
	"context"
	"log/slog"
	"ticketbooking/services/waitingroom/internal/store"
	"time"
)

type Worker struct {
	store     *store.Store
	carry     int
	perMinute int
}

func New(store *store.Store, perMinute int) *Worker {
	return &Worker{
		store:     store,
		perMinute: perMinute,
	}
}

func (w *Worker) take() int64 {
	w.carry += w.perMinute
	n := int64(w.carry / 60)
	w.carry = w.carry % 60
	return n
}

func (w *Worker) Tick(ctx context.Context) int64 {
	n := w.take()
	events, err := w.store.Events(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Event error", "err", err)
		return 0
	}

	var total int64
	for _, id := range events {
		popped, remaining, err := w.store.Admit(ctx, id, n)
		if err != nil {
			slog.ErrorContext(ctx, "Admit error", "event", id, "err", err)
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
