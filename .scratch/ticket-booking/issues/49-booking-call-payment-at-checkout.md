# 49: Booking: call Payment at checkout

**What to build:** Checkout now returns a real `client_secret` from the Payment Service, and survives a slow or failing Payment Service.

**Blocked by:** 39 Booking: start checkout (create pending booking), 44 Payment: create payment endpoint

**Status:** ready-for-agent

- [ ] Replace the fake `PaymentStarter` with an HTTP client using the standard library, with a 3 second timeout, 2 retries with backoff, and the booking's idempotency key
- [ ] Circuit breaker: after 5 consecutive failures, fail fast for 30 seconds (small hand-written breaker with tests)
- [ ] Payment unavailable: `POST /bookings` returns 503, the booking is not left `pending` (rolled back or cancelled), the hold stays
- [ ] Retrying `POST /bookings` after a Payment failure works
- [ ] Tests with a fake Payment server: success, timeout, 500, breaker open and half-open
