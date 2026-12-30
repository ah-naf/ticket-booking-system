# Ticket Booking

Event ticket booking system built as small Go services.

- Event: create and read events and seat layouts
- Search: full-text event search
- Booking: seat holds and bookings
- Payment: Stripe payments and refunds
- Notification: ticket and status emails
- Waiting Room: queue for busy events
- Gateway: nginx for routing and rate limits, plus a small Go service (`authz`) for JWT, role and queue-token checks

Design: [ARCHITECTURE.md](ARCHITECTURE.md). Tickets: [.scratch/ticket-booking/issues/README.md](.scratch/ticket-booking/issues/README.md).

Run `make build`, `make test`, `make lint`.

Floci and Terraform check: `make smoke-tf`, results in [docs/floci-support.md](docs/floci-support.md).

Local stack: copy `.env.example` to `.env`, then `make up`, `make down`, `make reset` (also deletes volumes).

| Thing | Port |
|---|---|
| Postgres | 5432 |
| Redis | 6379 |
| Floci (AWS) | 4566 |
| OpenSearch | 9200 |
| Gateway | 8080 |

OpenSearch listens on `127.0.0.1:9200` only, with security off, for local use. Check it with `sh deploy/docker/verify-opensearch.sh` after `make up`.
