package main

import (
	"context"
	"fmt"
	"log"
	"os/signal"
	"syscall"
	"time"

	"ticketbooking/pkg/service"
	"ticketbooking/services/search/internal/reindex"
)

func main() {
	var env service.Env
	cfg := reindex.Config{
		OpenSearchURL: env.Str("SEARCH_OPENSEARCH_URL", "http://localhost:9200"),
		EventURL:      env.Str("SEARCH_EVENT_URL", "http://localhost:8081"),
		Grace:         env.Duration("SEARCH_REINDEX_GRACE", 5*time.Minute),
	}
	if err := env.Err(); err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	counts, err := reindex.Run(ctx, cfg)
	fmt.Printf("events read=%d indexed=%d errors=%d\n", counts.Read, counts.Indexed, counts.Errors)
	if err != nil {
		stop()
		log.Fatal(err)
	}
}
