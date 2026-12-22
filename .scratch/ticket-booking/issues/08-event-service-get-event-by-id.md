# 08: Event Service: get event by id

**What to build:** Anyone can fetch an event with its details and seat layout by id, and the response tells caches how long it may be reused.

**Blocked by:** 07 Event Service: create event with seat layout

**Status:** ready-for-agent

- [x] `GET /events/{id}` returns 200 with event, venue, and seat layout. Unknown id returns 404 with the standard error shape
- [x] Response header `Cache-Control: public, s-maxage=60, stale-while-revalidate=300, stale-if-error=3600`
- [x] `ETag` header and `If-None-Match` support returning 304
- [x] Integration test covers 200, 404, and 304
