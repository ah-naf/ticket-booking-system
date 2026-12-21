# 53: Payment: refund on `booking.rejected`

**What to build:** Money for a rejected booking is returned automatically.

**Blocked by:** 06 Message contracts (`pkg/contracts`), 22 Shared SQS consumer (`pkg/consumer`), 44 Payment: create payment endpoint

**Status:** ready-for-agent

- [ ] Consumer for `payment-refunds-q` handles `booking.rejected`: refund through the gateway port, payment status `refunded`
- [ ] Refund is idempotent (gateway idempotency key derived from payment id). Duplicate message refunds once
- [ ] Payment not `succeeded` (nothing to refund): message acknowledged, log line written
- [ ] Test with the fake gateway
