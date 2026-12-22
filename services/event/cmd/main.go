package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"ticketbooking/pkg/db"
	"ticketbooking/pkg/service"
	"ticketbooking/services/event/internal/handler"
	"ticketbooking/services/event/internal/store"
)

func main() {
	var env service.Env
	dbURL := env.Required("EVENT_DATABASE_URL")
	addr := env.Str("EVENT_ADDR", ":8081")
	if err := env.Err(); err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	pool, err := db.Open(ctx, dbURL, "event")
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, store.Migrations()); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.Healthz)
	handler.New(store.New(pool)).Register(mux)
	if err := service.Run(ctx, addr, mux, 10*time.Second); err != nil {
		log.Fatal(err)
	}
}
