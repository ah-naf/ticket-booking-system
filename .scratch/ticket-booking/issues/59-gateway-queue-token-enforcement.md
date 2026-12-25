# 59: Gateway: queue token enforcement

**What to build:** For a hot event, nobody can hold or book a seat without having come through the waiting room.

**Blocked by:** 57 Gateway: JWT validation and user headers, 14 Waiting Room: status returns token when admitted, 15 Waiting Room: enable or disable per event

**Status:** ready-for-agent

- [ ] For `POST /holds` and `POST /bookings`, nginx asks authz, in the same call as the JWT check, to enforce the queue. `auth_request` cannot read the request body, so the client also sends the event in header `X-Event-Id`
- [ ] If the Waiting Room says the event has it enabled (`GET /internal/queue/{event_id}/enabled`, cached 10 seconds), require header `X-Queue-Token`
- [ ] Token checked with the shared secret using `pkg/queuetoken.Verify`: signature, expiry, `event_id` equals `X-Event-Id`, `user_id` equals the logged-in user. Failures, and a missing or invalid `X-Event-Id`, return 403 `queue_token_required` (nginx can relay only 401 and 403 from authz, so every queue failure uses that one code)
- [ ] Booking rejects a request whose body `event_id` differs from `X-Event-Id` (added to tickets 36 and 39). Without it, a token for event A could book event B. Covered by the Booking tests
- [ ] Events without a waiting room are unaffected
- [ ] If the Waiting Room is down: fail closed for events last known to be enabled, fail open for the rest (documented). The cache keeps the last answer for this
- [ ] Tests for each rule, with a fake Waiting Room. One nginx integration test checks the 403 body
