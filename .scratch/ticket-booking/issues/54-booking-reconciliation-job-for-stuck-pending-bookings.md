# 54: Booking: reconciliation job for stuck pending bookings

**What to build:** A booking whose payment result never arrived does not stay pending forever.

**Blocked by:** 48 Payment: payment status lookup by booking, 51 Booking: cancel on `payment.failed`

**Status:** ready-for-agent

- [ ] Job runs every minute and finds bookings `pending` older than 15 minutes
- [ ] For each, ask `GET /internal/payments/by-booking/{id}`. Gateway says `succeeded`: run the same confirm logic as the message consumer. `failed` or unknown after the window: run the cancel logic and ask Payment to cancel the intent
- [ ] Safe to run on two instances at once (advisory lock or `SKIP LOCKED`)
- [ ] Tests: webhook lost then confirmed by job, abandoned booking then cancelled
