.PHONY: build test lint up down reset smoke-tf reindex image-event image-search image-notification image-waitingroom tf-test tf-local-apply tf-local-destroy tf-local-verify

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

reindex:
	go run ./services/search/cmd/reindex

image-event:
	docker build -f deploy/docker/event.Dockerfile -t ticketbooking/event .

image-search:
	docker build -f deploy/docker/search.Dockerfile -t ticketbooking/search .

image-notification:
	docker build -f deploy/docker/notification.Dockerfile -t ticketbooking/notification .

image-waitingroom:
	docker build -f deploy/docker/waitingroom.Dockerfile -t ticketbooking/waitingroom .

image-gateway:
	docker build -f deploy/docker/gateway.Dockerfile -t ticketbooking/gateway .

TF_LOCAL = deploy/terraform/envs/local

tf-test:
	cd deploy/terraform/modules/messaging && terraform init -input=false && terraform test

tf-local-apply:
	cd $(TF_LOCAL) && terraform init -input=false && terraform apply -auto-approve -input=false
	cd $(TF_LOCAL) && terraform output -raw env_file > messaging.env

tf-local-destroy:
	cd $(TF_LOCAL) && terraform destroy -auto-approve -input=false
	rm -f $(TF_LOCAL)/messaging.env

tf-local-verify:
	$(TF_LOCAL)/verify.sh