package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sns"

	"ticketbooking/pkg/db"
	"ticketbooking/pkg/outbox"
	"ticketbooking/pkg/service"
	"ticketbooking/services/event/internal/handler"
	"ticketbooking/services/event/internal/store"
)

func main() {
	var env service.Env
	dbURL := env.Required("EVENT_DATABASE_URL")
	addr := env.Str("EVENT_ADDR", ":8081")
	createdARN := env.Required("SNS_TOPIC_EVENT_CREATED_ARN")
	updatedARN := env.Required("SNS_TOPIC_EVENT_UPDATED_ARN")
	if err := env.Err(); err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := db.Open(ctx, dbURL, "event")
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, store.Migrations()); err != nil {
		log.Fatal(err)
	}

	if err := outbox.Migrate(ctx, pool); err != nil {
		log.Fatal(err)
	}

	awsCfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatal(err)
	}
	pub := outbox.NewSNS(sns.NewFromConfig(awsCfg), map[string]string{"event-created": createdARN, "event-updated": updatedARN})
	relayDone := make(chan struct{})
	go func() {
		outbox.NewRelay(pool, pub, 0).Run(ctx)
		close(relayDone)
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.Healthz)
	handler.New(store.New(pool)).Register(mux)
	err = service.Run(ctx, addr, mux, 10*time.Second)
	stop()
	<-relayDone
	if err != nil {
		log.Fatal(err)
	}
}
