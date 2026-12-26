.PHONY: build test lint up down reset smoke-tf image-event image-waitingroom

build:
	go build ./...

test:
	go test ./...

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }

up:
	docker compose up -d --wait

down:
	docker compose down

reset:
	docker compose down -v

smoke-tf:
	deploy/terraform/smoke/run.sh

image-event:
	docker build -f deploy/docker/event.Dockerfile -t ticketbooking/event .

image-waitingroom:
	docker build -f deploy/docker/waitingroom.Dockerfile -t ticketbooking/waitingroom .

image-gateway:
	docker build -f deploy/docker/gateway.Dockerfile -t ticketbooking/gateway .