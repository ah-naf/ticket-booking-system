# 15: Waiting Room: enable or disable per event

**What to build:** An admin turns the waiting room on for a hot event, and other services can ask whether an event needs it.

**Blocked by:** 12 Waiting Room: join queue and see position

**Status:** ready-for-agent

- [ ] `PUT /queue/{event_id}/config` with `{enabled:true, rate_per_minute:N}` stores config in Redis. Requires admin (enforced later at the gateway, for now documented)
- [ ] `GET /internal/queue/{event_id}/enabled` returns `{enabled:bool}`. Not exposed through the gateway
- [ ] Admission worker uses the per-event rate and skips disabled events
- [ ] Joining a disabled event returns 409 `queue_not_enabled`
- [ ] Tests cover default (disabled), enable, change rate, disable
