package main

import (
	"context"
	"log"
	"net/http"
	"ticketbooking/pkg/redis"
	"ticketbooking/pkg/service"
	"ticketbooking/services/waitingroom/internal/handler"
	"ticketbooking/services/waitingroom/internal/store"
	"time"
)

func main() {
	var env service.Env

	redisAddr := env.Str("WAITINGROOM_REDIS_ADDR", "localhost:6379")
	addr := env.Str("WAITINGROOM_ADDR", ":8086")
	if err := env.Err(); err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	rdClient, err := redis.Open(ctx, redisAddr)
	if err != nil {
		log.Fatal(err)
	}
	defer rdClient.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.Healthz)
	handler.New(store.New(rdClient)).Register(mux)
	if err := service.Run(ctx, addr, mux, 10*time.Second); err != nil {
		log.Fatal(err)
	}
}
