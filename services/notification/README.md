# Notification service

Keeps each user's contact details in Postgres schema `notification`, so sending a message never calls the identity provider. Listens on `NOTIFICATION_ADDR` (default `:8085`) for `GET /healthz` only. It sends an email when a booking is confirmed or cancelled and when a payment fails.

## Container

`make image-notification` builds the image. `make up` starts it on `127.0.0.1:8085` after Postgres and Floci are healthy. Run `make tf-local-apply` first, because the service exits without `SQS_NOTIFICATION_Q_URL`. Compose sets the sender to `tickets@example.com` unless `NOTIFICATION_FROM_EMAIL` is set in `.env`. Verify that address in Floci with the `curl` under Run, or every send fails with `MessageRejected` and is retried. `make up` does not rebuild an existing image, so run `make image-notification` after changing the code. Stop any local `go run` of this service first, because it uses the same port.

## Run

```sh
make up
make tf-local-apply
curl --aws-sigv4 aws:amz:us-east-1:ses -u test:test -d 'Action=VerifyEmailIdentity&EmailAddress=tickets@example.com&Version=2010-12-01' localhost:4566/
set -a; . ./.env; . deploy/terraform/envs/local/messaging.env; set +a
NOTIFICATION_FROM_EMAIL=tickets@example.com AWS_ENDPOINT_URL=http://localhost:4566 go run ./services/notification/cmd
```

Migrations run at startup. The service exits if a required variable is missing or Postgres is down.

## Configuration

| Variable | Default |
|---|---|
| `NOTIFICATION_DATABASE_URL` | required, for example `postgres://notification:notification@localhost:5432/ticketbooking` |
| `NOTIFICATION_ADDR` | `:8085` |
| `SQS_NOTIFICATION_Q_URL` | required, written to `messaging.env` by `make tf-local-apply` |
| `NOTIFICATION_WEB_URL` | `http://localhost:8080`, the public address of the site. The payment-failed email links to `<url>/bookings/<booking id>` |
| `NOTIFICATION_FROM_EMAIL` | required, the sender address. SES rejects an address that is not verified (the `curl` above verifies it on Floci) |

The AWS SDK also reads `AWS_REGION`, the `AWS_*` keys and, for Floci, `AWS_ENDPOINT_URL`.

## Contacts

Table `user_contact`: `user_id` (primary key), `email`, `phone`, `channels` and `updated_at`.

`user.registered` and `user.updated` both carry the whole user, so both upsert the row and set `email`. A message replaces the row only if it occurred later than `updated_at`, which is the `occurred_at` of the last message applied. Repeats and late arrivals change nothing. `phone` and `channels` are not in the messages yet: `phone` stays empty and `channels` defaults to `{email}`, and an update never resets them. The user's `name` is not stored.

Code in this service reads a contact with `store.Store.Contact(ctx, userID)`. It returns `store.ErrNotFound` for an unknown user. There is no HTTP endpoint for it.

## Emails

The service looks up the user's email in `user_contact` and sends a text and an HTML part through SES. Every value is escaped in the HTML part.

| Message | Subject | Content |
|---|---|---|
| `booking.confirmed` | Your tickets for `<event>` | event, time (UTC), seats, booking id |
| `booking.cancelled` | Your booking for `<event>` was cancelled | event, seats, booking id, reason |
| `payment.failed` | Your payment failed | booking id, reason, link to try again |

A payment failure also makes Booking cancel the booking, so that user gets both the payment-failed and the cancelled email.

Each email is one row in `notification`, with a unique `dedupe_key` of message type and booking id, so each type sends once per booking. The row stays locked while the email is sent, so a duplicate or concurrent message finds it `sent` and does nothing.

| Case | Result |
|---|---|
| Sent | row `sent`, `attempts` + 1, message deleted |
| SES error | row `failed`, `attempts` + 1, `last_error` set, message stays in the queue and is sent again later |
| No contact row yet | nothing is written, message stays in the queue |

A crash after SES accepted the email but before the row is saved sends it again on the retry.

## Messages

The service reads `notification-q`: `user.registered`, `user.updated`, `booking.confirmed`, `booking.cancelled` and `payment.failed`. A message that fails stays in the queue and moves to the dead-letter queue after 5 receives. So a user who registers late still gets the email if the contact arrives within those retries, and otherwise the message waits in the dead-letter queue for a redrive. These are all the types the queue is subscribed to. Any other type fails the same way.

There is no `processed_messages` table here. User updates are ordered by time and emails by `dedupe_key`, so repeats are harmless.

## Test

`go test ./services/notification/...` needs Docker for Postgres and Floci. The email tests read the sent mail back from Floci's SES record, `GET /_aws/ses`.
