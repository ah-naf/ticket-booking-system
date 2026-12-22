# 07: Event Service: create event with seat layout

**What to build:** An admin posts an event with a venue, start time, and a list of seats with prices, and the event is stored. This is the first runnable service.

**Blocked by:** 04 Shared Postgres and Redis helpers (`pkg/db`, `pkg/redis`)

**Status:** ready-for-agent

- [x] `POST /events` accepts name, venue, city, category, start time, and seats (label and price each). Returns 201 with the event id
- [x] Migration creates tables in schema `event`: venues, events, seat layout
- [x] Validation: name required, start time in the future, at least one seat, unique seat labels, price above zero. Errors use the standard error shape with 400
- [x] Event and seats are saved in one transaction. A failing seat insert leaves no event behind (test)
- [ ] Service lives under `services/event/` with `cmd/` and `internal/` split into handler, store, and domain
- [ ] Integration test with a real Postgres container. `curl` example in the service README
- [ ] Authentication is not enforced yet (added in a later ticket)
