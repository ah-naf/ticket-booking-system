# 38: Booking: seat map shows held and pending seats

**What to build:** The seat map is honest: held seats and seats in checkout show as unavailable.

**Blocked by:** 35 Booking: seat map, 36 Booking: hold a seat

**Status:** ready-for-agent

- [ ] Seat status adds `held`: from Redis (`MGET` of the event's hold keys in one round trip) and from bookings in `pending` status
- [ ] A seat held by the requesting user shows `held_by_you` with its expiry
- [ ] Performance test: map for 5,000 seats answers with one Postgres query and one Redis `MGET` (assert call counts)
- [ ] Integration test: available, held, held by you, pending, booked
