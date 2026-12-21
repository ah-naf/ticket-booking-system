# 14: Waiting Room: status returns token when admitted

**What to build:** A waiting user polls and, once admitted, receives the token to use for booking.

**Blocked by:** 13 Waiting Room: admission worker and queue token

**Status:** ready-for-agent

- [ ] `GET /queue/{event_id}/status` returns `{state:"admitted", token:"...", expires_at:"..."}` for an admitted user
- [ ] A user not in the queue and not admitted gets `{state:"none"}`
- [ ] Admitted state after token expiry returns `none`
- [ ] Integration test walks a user through join, wait, admit, token verification
