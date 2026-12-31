package main

import (
	"context"
	"log"
	"net/http"
	"ticketbooking/pkg/service"
	"ticketbooking/services/search/internal/store"
	"time"
)

func main() {
	var env service.Env
	baseURL := env.Str("SEARCH_OPENSEARCH_URL", "http://localhost:9200")
	addr := env.Str("SEARCH_ADDR", ":8084")

	if err := env.Err(); err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	if err := store.New(baseURL).Setup(ctx); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.Healthz)
	if err := service.Run(ctx, addr, mux, 10*time.Second); err != nil {
		log.Fatal(err)
	}
}
