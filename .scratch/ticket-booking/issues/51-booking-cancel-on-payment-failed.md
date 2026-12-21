# 51: Booking: cancel on `payment.failed`

**What to build:** A failed payment frees the seat for others and tells the user.

**Blocked by:** 06 Message contracts (`pkg/contracts`), 50 Booking: confirm on `payment.succeeded`

**Status:** ready-for-agent

- [ ] Handles `payment.failed`: booking `pending` to `cancelled`, outbox row `booking.cancelled`, hold deleted
- [ ] Booking already `confirmed` or `cancelled`: no change
- [ ] Seat can be held and booked again afterwards (test)
