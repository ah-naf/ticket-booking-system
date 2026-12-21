# 48: Payment: payment status lookup by booking

**What to build:** Another service can ask what really happened to a booking's payment, straight from Stripe.

**Blocked by:** 44 Payment: create payment endpoint

**Status:** ready-for-agent

- [ ] `GET /internal/payments/by-booking/{booking_id}` returns our status and the gateway's live status
- [ ] Unknown booking returns 404
- [ ] Test with the fake gateway: our row says `created`, gateway says `succeeded`, response shows both
