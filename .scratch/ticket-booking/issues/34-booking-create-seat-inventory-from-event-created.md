# 34: Booking: create seat inventory from `event.created`

**What to build:** When an event is announced, every seat becomes bookable in the Booking Service, with its price copied in.

**Blocked by:** 22 Shared SQS consumer (`pkg/consumer`), 23 Event Service: publish `event.created` and `event.updated`

**Status:** ready-for-agent

- [ ] New service under `services/booking/` using the shared bootstrap and schema `booking`
- [ ] Table `seat_inventory` (seat_id, event_id, label, price, status `available` or `booked`). No foreign keys to other schemas
- [ ] Consumer for `booking-inventory-q` inserts all seats with `ON CONFLICT DO NOTHING`, so duplicates are harmless
- [ ] `event.updated` changes nothing in this ticket (seats are not editable)
- [ ] Integration test: publish `event.created`, all seats exist as `available`; publish again, still the same count
