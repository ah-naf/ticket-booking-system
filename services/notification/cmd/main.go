package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"ticketbooking/pkg/consumer"
	"ticketbooking/pkg/db"
	"ticketbooking/pkg/service"
	"ticketbooking/services/notification/internal/handler"
	"ticketbooking/services/notification/internal/mail"
	"ticketbooking/services/notification/internal/store"
)

func main() {
	var env service.Env
	dbURL := env.Required("NOTIFICATION_DATABASE_URL")
	addr := env.Str("NOTIFICATION_ADDR", ":8085")
	queueURL := env.Required("SQS_NOTIFICATION_Q_URL")
	from := env.Required("NOTIFICATION_FROM_EMAIL")
	webURL := strings.TrimRight(env.Str("NOTIFICATION_WEB_URL", "http://localhost:8080"), "/")
	if err := env.Err(); err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, dbURL, "notification")
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, store.Migrations()); err != nil {
		log.Fatal(err)
	}

	awsCfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		h := handler.New(store.New(pool), mail.New(ses.NewFromConfig(awsCfg), from), webURL)
		consumer.NewWithoutDB(sqs.NewFromConfig(awsCfg), queueURL, h.Handle).Run(ctx)
		close(done)
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.Healthz)
	err = service.Run(ctx, addr, mux, 10*time.Second)
	stop()
	<-done

	if err != nil {
		log.Fatal(err)
	}
}
