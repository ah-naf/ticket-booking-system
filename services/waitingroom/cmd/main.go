package main

import (
	"context"
	"log"
	"net/http"
	"ticketbooking/pkg/redis"
	"ticketbooking/pkg/service"
	"ticketbooking/services/waitingroom/internal/handler"
	"ticketbooking/services/waitingroom/internal/store"
	"ticketbooking/services/waitingroom/internal/worker"
	"time"
)

func main() {
	var env service.Env

	redisAddr := env.Str("WAITINGROOM_REDIS_ADDR", "localhost:6379")
	addr := env.Str("WAITINGROOM_ADDR", ":8086")
	perMinute := env.Int("WAITINGROOM_ADMIT_PER_MINUTE", 500)
	waitingRoomSecret := env.Required("WAITINGROOM_TOKEN_SECRET")
	if err := env.Err(); err != nil {
		log.Fatal(err)
	}

	if perMinute <= 0 {
		log.Fatal("WAITINGROOM_ADMIT_PER_MINUTE must be greater than 0")
	}

	if len(waitingRoomSecret) < 32 {
		log.Fatal("WAITINGROOM_TOKEN_SECRET must be at least 32 bytes")
	}

	ctx := context.Background()
	rdClient, err := redis.Open(ctx, redisAddr)
	if err != nil {
		log.Fatal(err)
	}
	defer rdClient.Close()

	redisStore := store.New(rdClient)

	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan struct{})

	go func() {
		worker.New(redisStore, perMinute).Run(workerCtx)
		close(done)
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", service.Healthz)
	handler.New(redisStore, []byte(waitingRoomSecret)).Register(mux)

	err = service.Run(ctx, addr, mux, 10*time.Second)
	cancel()
	<-done
	if err != nil {
		log.Fatal(err)
	}
}
