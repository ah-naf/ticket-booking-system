# 32: Notification: emails for cancellations and payment failures

**What to build:** Users also hear about cancelled bookings and failed payments.

**Blocked by:** 31 Notification: ticket email on `booking.confirmed`

**Status:** done

- [x] Handle `booking.cancelled` (cancellation notice) and `payment.failed` (payment failed with a link to retry)
- [x] Each has its own template and its own dedupe key type
- [x] Tests mirror the confirmed-email tests
