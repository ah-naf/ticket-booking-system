# 40: Booking: get booking

**What to build:** A user sees the status of their own booking, and only their own.

**Blocked by:** 39 Booking: start checkout (create pending booking)

**Status:** ready-for-agent

- [ ] `GET /bookings/{id}` returns status (`pending`, `confirmed`, `cancelled`), seat, event, timestamps
- [ ] Booking owned by another user returns 404 (do not reveal existence)
- [ ] Test for each status and for the wrong owner
