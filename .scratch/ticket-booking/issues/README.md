# Ticket Booking: Implementation Tickets

Source design: `ARCHITECTURE.md` (Step 8). One file per ticket, numbered in build order. Each ticket is one small feature with its own tests and acceptance criteria. Work a ticket only when everything it is blocked by is done.

## Conventions every ticket follows

- **Language and HTTP:** Go 1.22 or newer. Only the standard library `net/http` with `http.ServeMux` (method and wildcard patterns such as `GET /events/{id}`, read with `r.PathValue`). No third-party web framework.
- **Layout:** one `go.mod` at the root. `services/<name>/cmd` and `services/<name>/internal` (handler, store, domain). Shared code in `pkg/`. Terraform in `deploy/terraform/`. Dockerfiles in `deploy/docker/`. Docs in `docs/`.
- **Data libraries:** `pgx` for Postgres, `goose` for migrations, `go-redis`, AWS SDK for Go v2, `log/slog`, `testcontainers-go` for integration tests.
- **Database:** one Postgres, one schema and one login role per service. No cross-schema joins or foreign keys.
- **Messaging:** SNS topic per event type, one SQS queue per consumer with a DLQ. Producers write an outbox row in the same transaction. Consumers are idempotent. Message shapes live in `pkg/contracts` and `docs/contracts.md`.
- **AWS locally:** Floci at `http://localhost:4566`, dummy credentials. No real AWS calls.
- **Errors:** JSON shape `{"error":{"code":"...","message":"..."}}`.
- **Tests first:** each ticket writes its tests together with the feature. `make test` must pass before a ticket is done.
- **Seat model:** reserved seats (a seat has a label such as A12).

## Local ports

| Thing | Port |
|---|---|
| Gateway | 8080 |
| Event | 8081 |
| Booking | 8082 |
| Payment | 8083 |
| Search | 8084 |
| Notification | 8085 |
| Waiting Room | 8086 |
| Authz (gateway sidecar, internal) | 8087 |
| Keycloak | 8180 |
| Postgres | 5432 |
| Redis | 6379 |
| OpenSearch | 9200 |
| Floci (AWS) | 4566 |

## Order and dependencies

Easy, self-contained services come first (Event, Waiting Room, Gateway), then messaging, then Search and Notification, then the hard parts (Booking, Payment), then auth, infrastructure, and end-to-end proof. Services that depend on events from other services are built against the message contract, so they can be tested without the producer.

### Foundation

| # | Ticket | Blocked by |
|---|---|---|
| 01 | [Repo skeleton and Makefile](../done/01-repo-skeleton-and-makefile.md) | none |
| 02 | [Docker Compose base stack](../done/02-docker-compose-base-stack.md) | 01 |
| 03 | [Shared service bootstrap (`pkg/service`)](../done/03-shared-service-bootstrap-pkg-service.md) | 01 |
| 04 | [Shared Postgres and Redis helpers (`pkg/db`, `pkg/redis`)](../done/04-shared-postgres-and-redis-helpers-pkg-db-pkg-redis.md) | 02, 03 |
| 05 | [Floci and Terraform smoke test](../done/05-floci-and-terraform-smoke-test.md) | 02 |
| 06 | [Message contracts (`pkg/contracts`)](../done/06-message-contracts-pkg-contracts.md) | 01 |

### Event Service

| # | Ticket | Blocked by |
|---|---|---|
| 07 | [Event Service: create event with seat layout](../done/07-event-service-create-event-with-seat-layout.md) | 04 |
| 08 | [Event Service: get event by id](../done/08-event-service-get-event-by-id.md) | 07 |
| 09 | [Event Service: update event](../done/09-event-service-update-event.md) | 07 |
| 10 | [Event Service: internal event list for reindexing](../done/10-event-service-internal-event-list-for-reindexing.md) | 07 |
| 11 | [Event Service: Dockerfile and compose entry](../done/11-event-service-dockerfile-and-compose-entry.md) | 08 |

### Waiting Room

| # | Ticket | Blocked by |
|---|---|---|
| 12 | [Waiting Room: join queue and see position](../done/12-waiting-room-join-queue-and-see-position.md) | 04 |
| 13 | [Waiting Room: admission worker and queue token](../done/13-waiting-room-admission-worker-and-queue-token.md) | 12 |
| 14 | [Waiting Room: status returns token when admitted](../done/14-waiting-room-status-returns-token-when-admitted.md) | 13 |
| 15 | [Waiting Room: enable or disable per event](../done/15-waiting-room-enable-or-disable-per-event.md) | 12 |
| 16 | [Waiting Room: Dockerfile and compose entry](../done/16-waiting-room-dockerfile-and-compose-entry.md) | 14 |

### Gateway basics

| # | Ticket | Blocked by |
|---|---|---|
| 17 | [Gateway: nginx reverse proxy and routing](../done/17-gateway-reverse-proxy-and-routing.md) | 01 |
| 18 | [Gateway: per-IP rate limiting](18-gateway-per-ip-rate-limiting.md) | 17 |
| 19 | [Gateway: Dockerfile and compose entry](19-gateway-dockerfile-and-compose-entry.md) | 17 |

### Messaging foundation

| # | Ticket | Blocked by |
|---|---|---|
| 20 | [Terraform: messaging module (SNS, SQS, DLQs)](20-terraform-messaging-module-sns-sqs-dlqs.md) | 05 |
| 21 | [Shared outbox (`pkg/outbox`)](21-shared-outbox-pkg-outbox.md) | 04, 06, 20 |
| 22 | [Shared SQS consumer (`pkg/consumer`)](22-shared-sqs-consumer-pkg-consumer.md) | 04, 06, 20 |
| 23 | [Event Service: publish `event.created` and `event.updated`](23-event-service-publish-event-created-and-event-updated.md) | 08, 09, 21 |

### Search Service

| # | Ticket | Blocked by |
|---|---|---|
| 24 | [Compose: OpenSearch container](24-compose-opensearch-container.md) | 02 |
| 25 | [Search: index mapping, upsert and delete](../done/25-search-index-mapping-upsert-and-delete.md) | 03, 24 |
| 26 | [Search: search endpoint](../done/26-search-search-endpoint.md) | 25 |
| 27 | [Search: index events from `event.created` and `event.updated`](../done/27-search-index-events-from-event-created-and-event-updated.md) | 22, 23, 25 |
| 28 | [Search: reindex command with alias swap](../done/28-search-reindex-command-with-alias-swap.md) | 10, 26 |
| 29 | [Search: Dockerfile and compose entry](../done/29-search-dockerfile-and-compose-entry.md) | 26 |

### Notification Service

| # | Ticket | Blocked by |
|---|---|---|
| 30 | [Notification: contact store from user events](../done/30-notification-contact-store-from-user-events.md) | 22, 06 |
| 31 | [Notification: ticket email on `booking.confirmed`](../done/31-notification-ticket-email-on-booking-confirmed.md) | 30, 06, 22 |
| 32 | [Notification: emails for cancellations and payment failures](../done/32-notification-emails-for-cancellations-and-payment-failures.md) | 31 |
| 33 | [Notification: Dockerfile and compose entry](../done/33-notification-dockerfile-and-compose-entry.md) | 31 |

### Booking Service

| # | Ticket | Blocked by |
|---|---|---|
| 34 | [Booking: create seat inventory from `event.created`](34-booking-create-seat-inventory-from-event-created.md) | 22, 23 |
| 35 | [Booking: seat map](35-booking-seat-map.md) | 34 |
| 36 | [Booking: hold a seat](36-booking-hold-a-seat.md) | 04, 34 |
| 37 | [Booking: release a hold](37-booking-release-a-hold.md) | 36 |
| 38 | [Booking: seat map shows held and pending seats](38-booking-seat-map-shows-held-and-pending-seats.md) | 35, 36 |
| 39 | [Booking: start checkout (create pending booking)](39-booking-start-checkout-create-pending-booking.md) | 36 |
| 40 | [Booking: get booking](40-booking-get-booking.md) | 39 |
| 41 | [Booking: rebuild holds after a Redis restart](41-booking-rebuild-holds-after-a-redis-restart.md) | 39 |
| 42 | [Booking: Dockerfile and compose entry](42-booking-dockerfile-and-compose-entry.md) | 38, 40 |

### Payment Service

| # | Ticket | Blocked by |
|---|---|---|
| 43 | [Payment: gateway port with fake and Stripe adapters](43-payment-gateway-port-with-fake-and-stripe-adapters.md) | 03 |
| 44 | [Payment: create payment endpoint](44-payment-create-payment-endpoint.md) | 04, 43 |
| 45 | [Payment: Stripe webhook endpoint](45-payment-stripe-webhook-endpoint.md) | 44 |
| 46 | [Payment: webhook success publishes `payment.succeeded`](46-payment-webhook-success-publishes-payment-succeeded.md) | 21, 45, 06 |
| 47 | [Payment: webhook failure publishes `payment.failed`](47-payment-webhook-failure-publishes-payment-failed.md) | 46 |
| 48 | [Payment: payment status lookup by booking](48-payment-payment-status-lookup-by-booking.md) | 44 |
| 49 | [Booking: call Payment at checkout](49-booking-call-payment-at-checkout.md) | 39, 44 |
| 50 | [Booking: confirm on `payment.succeeded`](50-booking-confirm-on-payment-succeeded.md) | 06, 21, 22, 39 |
| 51 | [Booking: cancel on `payment.failed`](51-booking-cancel-on-payment-failed.md) | 06, 50 |
| 52 | [Booking: reject late `payment.succeeded` for a cancelled booking](52-booking-reject-late-payment-succeeded-for-a-cancelled-bookin.md) | 50, 51 |
| 53 | [Payment: refund on `booking.rejected`](53-payment-refund-on-booking-rejected.md) | 06, 22, 44 |
| 54 | [Booking: reconciliation job for stuck pending bookings](54-booking-reconciliation-job-for-stuck-pending-bookings.md) | 48, 51 |
| 55 | [Payment: Dockerfile, compose entry, and Stripe CLI notes](55-payment-dockerfile-compose-entry-and-stripe-cli-notes.md) | 47 |

### Auth

| # | Ticket | Blocked by |
|---|---|---|
| 56 | [Compose: Keycloak with imported realm](56-compose-keycloak-with-imported-realm.md) | 02 |
| 57 | [Gateway: JWT validation and user headers](57-gateway-jwt-validation-and-user-headers.md) | 03, 17, 56 |
| 58 | [Gateway: admin role for event changes](58-gateway-admin-role-for-event-changes.md) | 57, 07 |
| 59 | [Gateway: queue token enforcement](59-gateway-queue-token-enforcement.md) | 57, 14, 15 |
| 60 | [Gateway: per-user rate limit](60-gateway-per-user-rate-limit.md) | 18, 57 |
| 61 | [Keycloak sync worker](61-keycloak-sync-worker.md) | 20, 21, 56 |

### Infrastructure and edge

| # | Ticket | Blocked by |
|---|---|---|
| 62 | [Terraform: data stores module](62-terraform-data-stores-module.md) | 05 |
| 63 | [Terraform: static site and CDN module](63-terraform-static-site-and-cdn-module.md) | 05 |
| 64 | [Terraform: load balancer module](64-terraform-load-balancer-module.md) | 05 |
| 65 | [Terraform: IAM and SES module](65-terraform-iam-and-ses-module.md) | 20 |
| 66 | [Terraform: CloudWatch alarms for DLQs](66-terraform-cloudwatch-alarms-for-dlqs.md) | 20 |
| 67 | [Terraform: ECS module for all services](67-terraform-ecs-module-for-all-services.md) | 20, 11, 57, 16, 19, 29, 33, 42, 55, 61, 62, 64, 65 |
| 68 | [Event Service: invalidate CDN cache after update](68-event-service-invalidate-cdn-cache-after-update.md) | 09, 63 |
| 69 | [Static pages: event page and waiting room page](69-static-pages-event-page-and-waiting-room-page.md) | 14, 63 |

### Verification

| # | Ticket | Blocked by |
|---|---|---|
| 70 | [End-to-end happy path script](70-end-to-end-happy-path-script.md) | 27, 31, 42, 49, 50, 55, 59, 11, 16, 29, 33 |
| 71 | [Failure drills](71-failure-drills.md) | 70 |

