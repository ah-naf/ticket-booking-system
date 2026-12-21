# 55: Payment: Dockerfile, compose entry, and Stripe CLI notes

**What to build:** `make up` starts Payment and a developer can receive real Stripe test webhooks locally.

**Blocked by:** 47 Payment: webhook failure publishes `payment.failed`

**Status:** ready-for-agent

- [ ] Dockerfile and compose service `payment` on port 8083 with config `PAYMENT_GATEWAY=fake|stripe`
- [ ] `docs/stripe-local.md` explains: test keys, `stripe listen --forward-to localhost:8083/webhooks/stripe`, how to trigger `payment_intent.succeeded`
- [ ] With `fake`, an extra dev-only endpoint (enabled by config only) can trigger a signed success or failure webhook for a payment, used by e2e tests
- [ ] `make image-payment` builds the image
