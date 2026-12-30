# Message contracts

Go types: `pkg/contracts`. Design: `ARCHITECTURE.md`, messaging section.

## Envelope

Every message is this JSON. SNS to SQS uses raw delivery, so consumers see it directly. Keep it under 256 KB.

```json
{
  "message_id": "6f1c2f0e-8a57-4d0e-9a53-3c1f6f9d2b11",
  "type": "booking.confirmed",
  "occurred_at": "2026-01-15T10:30:00Z",
  "payload": {}
}
```

## Rules

- Topic name is the type with `.` replaced by `-`.
- AWS requires FIFO topics, queues and DLQs to end in `.fifo` (`payment-succeeded.fifo`, `payment-refunds-q.fifo`, `payment-refunds-q-dlq.fifo`). Names in this document are the logical names without the suffix. Services read ARNs and URLs from `deploy/terraform/envs/local/messaging.env` and never build names. FIFO: every topic except `event-*`, every queue except `booking-inventory-q` and `search-index-q`.
- Partition key is the FIFO `MessageGroupId`. Standard queues ignore it. FIFO `MessageDeduplicationId` is `message_id`.
- Booking and payment events carry `user_id` only, never an email. Notification looks up contact info from `user.*` events.
- `user_id` is the Keycloak `sub` (string). Other IDs are 64-bit integers.
- Money is an integer in the smallest currency unit.

## Events

| Type | Producer | Consumers (queue) | SNS topic | Partition key |
|---|---|---|---|---|
| `event.created` | Event | Booking (`booking-inventory-q`), Search (`search-index-q`) | `event-created` | `event_id` |
| `event.updated` | Event | Booking (`booking-inventory-q`), Search (`search-index-q`) | `event-updated` | `event_id` |
| `payment.succeeded` | Payment | Booking (`booking-payments-q`) | `payment-succeeded` | `booking_id` |
| `payment.failed` | Payment | Booking (`booking-payments-q`), Notification (`notification-q`) | `payment-failed` | `booking_id` |
| `booking.confirmed` | Booking | Notification (`notification-q`) | `booking-confirmed` | `booking_id` |
| `booking.cancelled` | Booking | Notification (`notification-q`) | `booking-cancelled` | `booking_id` |
| `booking.rejected` | Booking | Payment (`payment-refunds-q`) | `booking-rejected` | `booking_id` |
| `user.registered` | Keycloak plugin | Notification (`notification-q`) | `user-registered` | `user_id` |
| `user.updated` | Keycloak plugin | Notification (`notification-q`) | `user-updated` | `user_id` |

Each queue has a DLQ named `<queue>-dlq`.

## Payload examples

`event.created` (`event.updated` has the same shape, a full snapshot):

```json
{"event_id": 42, "name": "Rock Night", "venue_name": "City Arena", "city": "Dhaka", "category": "concert", "starts_at": "2026-03-01T19:00:00Z", "seats": [{"label": "A12", "price": 5000}], "version": 1}
```

`version` starts at 1 on create and goes up by 1 on every update. Consumers ignore a message whose version is not higher than the one they hold, because standard SNS/SQS can deliver late or twice.

`payment.succeeded`:

```json
{"payment_id": 7, "booking_id": 101, "user_id": "3b9f0c1e-1d2a-4c55-8f0e-5a1c7e9b2d44", "amount": 5000, "currency": "usd"}
```

`payment.failed`:

```json
{"payment_id": 7, "booking_id": 101, "user_id": "3b9f0c1e-1d2a-4c55-8f0e-5a1c7e9b2d44", "reason": "card_declined"}
```

`booking.confirmed`:

```json
{"booking_id": 101, "user_id": "3b9f0c1e-1d2a-4c55-8f0e-5a1c7e9b2d44", "event_id": 42, "event_name": "Rock Night", "starts_at": "2026-03-01T19:00:00Z", "seats": ["A12"]}
```

`booking.cancelled`:

```json
{"booking_id": 101, "user_id": "3b9f0c1e-1d2a-4c55-8f0e-5a1c7e9b2d44", "event_id": 42, "event_name": "Rock Night", "seats": ["A12"], "reason": "payment_failed"}
```

`booking.rejected` (late payment for a cancelled booking, Payment refunds it):

```json
{"booking_id": 101, "user_id": "3b9f0c1e-1d2a-4c55-8f0e-5a1c7e9b2d44", "event_id": 42, "reason": "booking_cancelled"}
```

`user.registered` (`user.updated` has the same shape):

```json
{"user_id": "3b9f0c1e-1d2a-4c55-8f0e-5a1c7e9b2d44", "email": "a@example.com", "name": "Ada"}
```
