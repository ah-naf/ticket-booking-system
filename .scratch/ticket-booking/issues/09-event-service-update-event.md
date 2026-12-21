# 09: Event Service: update event

**What to build:** An admin changes an event's name, time, or venue details, and a later read shows the change.

**Blocked by:** 07 Event Service: create event with seat layout

**Status:** ready-for-agent

- [ ] `PUT /events/{id}` updates name, venue, city, category, and start time. Returns 200 with the updated event
- [ ] Seat layout is not editable in this ticket. A body that changes seats returns 400
- [ ] Unknown id returns 404. Same validation as create
- [ ] `updated_at` changes. `ETag` from the get endpoint changes
- [ ] Integration test covers success, 404, and validation failure
