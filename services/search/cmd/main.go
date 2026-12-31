package main

import (
	"context"
	"log"
	"net/http"
	"ticketbooking/pkg/service"
	"ticketbooking/services/search/internal/handler"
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
	s := store.New(baseURL)
	if err := s.Setup(ctx); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.Healthz)
	handler.New(s).Register(mux)
	if err := service.Run(ctx, addr, mux, 10*time.Second); err != nil {
		log.Fatal(err)
	}
}
