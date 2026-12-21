.PHONY: build test lint up down reset smoke-tf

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
