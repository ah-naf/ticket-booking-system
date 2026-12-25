# 39: Booking: start checkout (create pending booking)

**What to build:** A user with a hold confirms they want to buy, and gets a pending booking that blocks everyone else. Pressing the button twice creates one booking.

**Blocked by:** 36 Booking: hold a seat

**Status:** ready-for-agent

- [ ] `POST /bookings` with `seat_id`, `event_id`, and header `Idempotency-Key`. Requires the caller to own the hold, else 409 `hold_expired`
- [ ] Creates a booking row with status `pending`. Partial unique index on `seat_id` for status `pending` or `confirmed` guarantees one live booking per seat (test via direct inserts)
- [ ] Extends the hold to 15 minutes with an owner-checked Lua script
- [ ] Same `Idempotency-Key` returns the existing booking with 200 instead of 201
- [ ] Payment is not called in this ticket: a `PaymentStarter` interface returns a fake `client_secret`. A later ticket replaces the fake
- [ ] Response: booking id, status `pending`, `client_secret`
- [ ] Rejects a request whose body `event_id` differs from header `X-Event-Id` with 400 `event_mismatch` (the gateway checks the queue token against that header, ticket 59). Test included
