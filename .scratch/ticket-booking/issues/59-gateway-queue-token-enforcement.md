# 59: Gateway: queue token enforcement

**What to build:** For a hot event, nobody can hold or book a seat without having come through the waiting room.

**Blocked by:** 57 Gateway: JWT validation and user headers, 14 Waiting Room: status returns token when admitted, 15 Waiting Room: enable or disable per event

**Status:** ready-for-agent

- [ ] For `POST /holds` and `POST /bookings`, if the Waiting Room says the event has it enabled (cached for 10 seconds), require header `X-Queue-Token`
- [ ] Token checked with the shared secret: signature, expiry, `event_id` equals the request's event, `user_id` equals the logged-in user. Failures return 403 `queue_token_required`
- [ ] Events without a waiting room are unaffected
- [ ] If the Waiting Room is down: fail closed for events known to be enabled, fail open for the rest (documented)
- [ ] Tests for each rule
