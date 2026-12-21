# 35: Booking: seat map

**What to build:** A user opens an event and sees which seats are free or taken.

**Blocked by:** 34 Booking: create seat inventory from `event.created`

**Status:** ready-for-agent

- [ ] `GET /events/{id}/seats` returns each seat with label, price, status (`available` or `booked`). Unknown event returns 404
- [ ] Response header `Cache-Control: no-store` (live data)
- [ ] Integration test with a mix of available and booked seats
