# Event service

Stores events, venues and seat layouts in Postgres schema `event`. Listens on `EVENT_ADDR` (default `:8081`).
Authentication is not enforced yet.

## Run

```sh
make up
export EVENT_DATABASE_URL=postgres://event:event@localhost:5432/ticketbooking
go run ./services/event/cmd
```

Migrations run at startup. Also set `SNS_TOPIC_EVENT_CREATED_ARN` and `SNS_TOPIC_EVENT_UPDATED_ARN` (run `make tf-local-apply` and source `deploy/terraform/envs/local/messaging.env`), and for Floci `AWS_ENDPOINT_URL=http://localhost:4566` with the `AWS_*` keys from `.env.example`.

## Messages

Creating or updating an event writes `event.created` / `event.updated` to an outbox table in the same transaction. A background relay publishes them to SNS, so a crash after commit loses nothing. Messages can arrive more than once. Each carries a `version` that rises with every update.

## Create an event

```sh
curl -i -X POST localhost:8081/events -H 'Content-Type: application/json' -d '{
  "name": "Rock Night",
  "venue": "City Arena",
  "city": "Dhaka",
  "category": "concert",
  "starts_at": "2030-03-01T19:00:00Z",
  "seats": [{"label": "A1", "price": 5000}, {"label": "A2", "price": 5000}]
}'
```

Returns `201` with `{"id":1}`. Invalid input returns `400` with `{"error":{"code":"invalid_event","message":"..."}}`.

## Test

`go test ./services/event/...` needs Docker for the Postgres container.

## Get an event

```sh
curl -i localhost:8081/events/1
```

Returns `200` with the event and its seats, `404` for an unknown id. The response carries `Cache-Control` and an `ETag`. Send it back as `If-None-Match` to get `304`.

## Update an event

```sh
curl -i -X PUT localhost:8081/events/1 -H 'Content-Type: application/json' -d '{
  "name": "Rock Night II",
  "venue": "City Arena",
  "city": "Dhaka",
  "category": "concert",
  "starts_at": "2030-03-02T19:00:00Z"
}'
```

Returns `200` with the updated event, `404` for an unknown id. A body with `seats` returns `400`, because the seat layout cannot be changed.

## Internal event list

```sh
curl 'localhost:8081/internal/events?after_id=0&limit=100'
```

For services that rebuild their own copy, such as Search reindexing. Not exposed through the gateway: it must never route `/internal/**`.

Returns events ordered by id: `{"events":[{"id","name","venue_name","city","category","starts_at","min_price"}],"next_after_id":N}`. Pass `next_after_id` as `after_id` for the next page. It is `null` on the last page. Default `limit` is 100, maximum 500 (larger values are capped).

## Container

`make image-event` builds the image. `make up` starts it with Postgres on `127.0.0.1:8081`. Stop any local `go run` of this service first, because it uses the same port.
