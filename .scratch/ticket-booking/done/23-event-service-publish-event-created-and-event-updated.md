# 23: Event Service: publish `event.created` and `event.updated`

**What to build:** Creating or updating an event also announces it to the rest of the system, safely, even if the service crashes right after saving.

**Blocked by:** 08 Event Service: get event by id, 09 Event Service: update event, 21 Shared outbox (`pkg/outbox`)

**Status:** done

- [x] Event create and update write an outbox row in the same transaction as the change
- [x] Message follows `pkg/contracts`: includes the denormalized fields search needs, seat list with prices (for booking inventory), and a version number that increases with every update
- [x] Partition key is `event_id`
- [x] Event Service runs the outbox relay as a background loop
- [x] Test: kill the service between commit and publish, restart, message still arrives
- [x] Verified with Floci: create an event, read one message from each of `booking-inventory-q` and `search-index-q`
