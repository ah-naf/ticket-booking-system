# 36: Booking: hold a seat

**What to build:** A user selects a seat and it is reserved for them for 10 minutes. A second user trying the same seat is told it is taken, right away.

**Blocked by:** 04 Shared Postgres and Redis helpers (`pkg/db`, `pkg/redis`), 34 Booking: create seat inventory from `event.created`

**Status:** ready-for-agent

- [ ] `POST /holds` with `event_id` and `seat_id`. User id from `X-User-Id`. Returns 200 with `expires_at`
- [ ] Redis key `hold:{event_id}:{seat_id}` = user id, set with `SET NX EX 600`
- [ ] Seat already booked in the database returns 409 `seat_taken`. Held by someone else returns 409 `seat_taken`. Holding your own seat again refreshes nothing and returns the same expiry
- [ ] Per-user limit of 4 active holds per event (config). The fifth returns 409 `hold_limit`
- [ ] Concurrency test: 50 goroutines race for one seat, exactly one succeeds
- [ ] TTL expiry test with a short TTL in test config: seat can be held again
- [ ] Rejects a request whose body `event_id` differs from header `X-Event-Id` with 400 `event_mismatch` (the gateway checks the queue token against that header, ticket 59). Test included
