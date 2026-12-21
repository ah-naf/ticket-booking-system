# 52: Booking: reject late `payment.succeeded` for a cancelled booking

**What to build:** If money arrives for a seat we no longer hold for that user, we say so and the money goes back.

**Blocked by:** 50 Booking: confirm on `payment.succeeded`, 51 Booking: cancel on `payment.failed`

**Status:** ready-for-agent

- [ ] `payment.succeeded` for a booking in status `cancelled`, or whose seat is booked by another booking: no seat change, outbox row `booking.rejected` with booking id and reason
- [ ] Duplicate message publishes one `booking.rejected`
- [ ] Tests: cancelled booking, and the race where another user booked the freed seat
