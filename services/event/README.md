# Event service

Stores events, venues and seat layouts in Postgres schema `event`. Listens on `EVENT_ADDR` (default `:8081`).
Authentication is not enforced yet.

## Run

```sh
make up
export EVENT_DATABASE_URL=postgres://event:event@localhost:5432/ticketbooking
go run ./services/event/cmd
```

Migrations run at startup.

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
