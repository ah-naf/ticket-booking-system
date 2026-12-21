# 13: Waiting Room: admission worker and queue token

**What to build:** Users leave the queue at a steady rate, and each admitted user receives a signed token that proves they were admitted.

**Blocked by:** 12 Waiting Room: join queue and see position

**Status:** ready-for-agent

- [ ] Background worker runs every second: pops up to `N/60` users with `ZPOPMIN`. `N` (users per minute) is config per service, default 500
- [ ] Admitted users get Redis key `admitted:{event_id}:{user_id}` with TTL 10 minutes
- [ ] Token is a JWT signed with HS256 and a configured secret. Claims: `event_id`, `user_id`, `exp` (10 minutes). Token issuing code is its own small package with tests (valid, expired, wrong secret, wrong event)
- [ ] Worker does not double-admit under two running instances (use an atomic pop, test with two workers)
- [ ] Metric or log line each tick: popped count and remaining queue length
