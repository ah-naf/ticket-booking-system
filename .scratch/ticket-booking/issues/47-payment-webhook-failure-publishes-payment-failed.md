# 47: Payment: webhook failure publishes `payment.failed`

**What to build:** A declined card is recorded and announced.

**Blocked by:** 46 Payment: webhook success publishes `payment.succeeded`

**Status:** ready-for-agent

- [ ] Webhook `payment_intent.payment_failed`: payment becomes `failed`, outbox row for `payment.failed` (key `booking_id`, reason included)
- [ ] A `failed` payment later followed by success (user retried with another card) is allowed: status moves to `succeeded`
- [ ] Integration test with signed fake webhooks
