# 44: Payment: create payment endpoint

**What to build:** Booking can ask Payment to charge for a booking and gets back what the browser needs to pay. Asking twice does not charge twice.

**Blocked by:** 04 Shared Postgres and Redis helpers (`pkg/db`, `pkg/redis`), 43 Payment: gateway port with fake and Stripe adapters

**Status:** ready-for-agent

- [ ] `POST /internal/payments` with `booking_id`, `user_id`, amount, currency, idempotency key. Returns payment id, `client_secret`
- [ ] Table `payments` (id, booking_id, user_id, amount, currency, status `created/succeeded/failed/refunded`, intent id unique, idempotency key unique)
- [ ] Same idempotency key returns the same payment and same `client_secret`
- [ ] Gateway failure returns 502 and leaves no half-created row (test)
- [ ] Not exposed through the gateway (documented)
