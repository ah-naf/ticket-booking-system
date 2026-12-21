# 12: Waiting Room: join queue and see position

**What to build:** A user joins the queue for a hot event and is told their position. Joining twice keeps the original place.

**Blocked by:** 04 Shared Postgres and Redis helpers (`pkg/db`, `pkg/redis`)

**Status:** ready-for-agent

- [ ] New service under `services/waitingroom/` using the shared bootstrap
- [ ] `POST /queue/{event_id}/join` adds the user to a Redis sorted set `queue:{event_id}` with arrival time as score (`ZADD NX`). Returns 200 with position. The user id comes from header `X-User-Id` (set by the gateway later)
- [ ] `GET /queue/{event_id}/status` returns `{state:"waiting", position:N}` using `ZRANK`
- [ ] Same user joining twice keeps the first position (test)
- [ ] Missing `X-User-Id` returns 401
- [ ] Tests run against a real Redis container. Order is preserved for 1000 sequential joins
