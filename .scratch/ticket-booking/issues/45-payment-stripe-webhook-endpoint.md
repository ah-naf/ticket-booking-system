# 45: Payment: Stripe webhook endpoint

**What to build:** Stripe's notifications are accepted only if genuine, and each one is processed once.

**Blocked by:** 44 Payment: create payment endpoint

**Status:** ready-for-agent

- [ ] `POST /webhooks/stripe` verifies the `Stripe-Signature` header using the webhook secret (HMAC and timestamp tolerance, implemented with the standard library). Bad signature returns 400
- [ ] Table `stripe_events(stripe_event_id primary key)`. Second delivery of the same event id returns 200 and does nothing
- [ ] Unknown event types return 200 and are logged
- [ ] Returns 200 only after the local transaction commits
- [ ] Tests: valid, bad signature, old timestamp, duplicate
