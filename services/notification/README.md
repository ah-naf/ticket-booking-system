# Notification service

Keeps each user's contact details in Postgres schema `notification`, so sending a message never calls the identity provider. Listens on `NOTIFICATION_ADDR` (default `:8085`) for `GET /healthz` only. Sending emails comes in later tickets, and the container comes in ticket 33.

## Run

```sh
make up
make tf-local-apply
set -a; . ./.env; . deploy/terraform/envs/local/messaging.env; set +a
AWS_ENDPOINT_URL=http://localhost:4566 go run ./services/notification/cmd
```

Migrations run at startup. The service exits if a required variable is missing or Postgres is down.

## Configuration

| Variable | Default |
|---|---|
| `NOTIFICATION_DATABASE_URL` | required, for example `postgres://notification:notification@localhost:5432/ticketbooking` |
| `NOTIFICATION_ADDR` | `:8085` |
| `SQS_NOTIFICATION_Q_URL` | required, written to `messaging.env` by `make tf-local-apply` |

The AWS SDK also reads `AWS_REGION`, the `AWS_*` keys and, for Floci, `AWS_ENDPOINT_URL`.

## Contacts

Table `user_contact`: `user_id` (primary key), `email`, `phone`, `channels` and `updated_at`.

`user.registered` and `user.updated` both carry the whole user, so both upsert the row and set `email`. A message replaces the row only if it occurred later than `updated_at`, which is the `occurred_at` of the last message applied. Repeats and late arrivals change nothing. `phone` and `channels` are not in the messages yet: `phone` stays empty and `channels` defaults to `{email}`, and an update never resets them. The user's `name` is not stored.

Code in this service reads a contact with `store.Store.Contact(ctx, userID)`. It returns `store.ErrNotFound` for an unknown user. There is no HTTP endpoint for it.

## Messages

The service reads `notification-q`. Each message is deduplicated by message id in `processed_messages` and applied in one transaction. A message that fails stays in the queue and moves to the dead-letter queue after 5 receives. Any other message type on the queue, such as `booking.confirmed`, fails the same way until the ticket that handles it exists. Redrive the dead-letter queue then.

## Test

`go test ./services/notification/...` needs Docker for Postgres.
