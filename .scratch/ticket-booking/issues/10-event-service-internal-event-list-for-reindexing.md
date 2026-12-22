# 10: Event Service: internal event list for reindexing

**What to build:** Another service can walk through every event page by page to rebuild its own copy.

**Blocked by:** 07 Event Service: create event with seat layout

**Status:** ready-for-agent

- [x] `GET /internal/events?after_id=&limit=` returns events ordered by id with a `next_after_id` cursor. Default limit 100, max 500
- [x] Each item has the same denormalized fields the search index needs: id, name, venue name, city, category, start time, minimum price
- [x] Path is under `/internal/` and documented as not exposed through the gateway
- [x] Integration test pages through 250 events and sees each exactly once
