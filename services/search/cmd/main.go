package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"ticketbooking/pkg/consumer"
	"ticketbooking/pkg/service"
	"ticketbooking/services/search/internal/handler"
	"ticketbooking/services/search/internal/indexer"
	"ticketbooking/services/search/internal/store"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

func main() {
	var env service.Env
	baseURL := env.Str("SEARCH_OPENSEARCH_URL", "http://localhost:9200")
	addr := env.Str("SEARCH_ADDR", ":8084")
	queueURL := env.Required("SQS_SEARCH_INDEX_Q_URL")
	if err := env.Err(); err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	s := store.New(baseURL)
	if err := s.Setup(ctx); err != nil {
		log.Fatal(err)
	}

	awsCfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatal(err)
	}

	done := make(chan struct{})

	go func() {
		consumer.NewWithoutDB(sqs.NewFromConfig(awsCfg), queueURL, indexer.Handler(s)).Run(ctx)
		close(done)
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.Healthz)
	handler.New(s).Register(mux)
	err = service.Run(ctx, addr, mux, 10*time.Second)
	stop()
	<-done

	if err != nil {
		log.Fatal(err)
	}
}
