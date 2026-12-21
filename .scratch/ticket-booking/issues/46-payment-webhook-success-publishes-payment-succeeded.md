# 46: Payment: webhook success publishes `payment.succeeded`

**What to build:** A successful card payment marks the payment succeeded and tells the rest of the system, reliably.

**Blocked by:** 21 Shared outbox (`pkg/outbox`), 45 Payment: Stripe webhook endpoint, 06 Message contracts (`pkg/contracts`)

**Status:** ready-for-agent

- [ ] Webhook `payment_intent.succeeded`: in one transaction set the payment to `succeeded` and write outbox row for `payment.succeeded` (key `booking_id`)
- [ ] Payment Service runs the outbox relay
- [ ] Event already processed or payment already `succeeded`: no second outbox row
- [ ] Integration test with a signed fake webhook: payment row and outbox row exist, message arrives in `booking-payments-q`
