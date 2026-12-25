# 60: Gateway: per-user rate limit

**What to build:** A logged-in user cannot hammer the booking endpoints, regardless of how many IPs they use.

**Blocked by:** 18 Gateway: per-IP rate limiting, 57 Gateway: JWT validation and user headers

**Status:** ready-for-agent

- [ ] Second limit keyed by `X-User-Id`, applied to protected routes, with separate stricter settings for `POST /holds` and `POST /bookings`
- [ ] nginx checks `limit_req` before `auth_request`, so the user id is not known yet. Solution: after auth, the request passes to a second, internal nginx `server` block (loopback or unix socket only, unreachable from outside) that applies the per-user limit and proxies to the service. The header cannot be spoofed because ticket 57 strips it at the first block
- [ ] A request reaching the internal block without `X-User-Id` is rejected (fail closed)
- [ ] Over the limit returns 429 with `Retry-After` and the standard error shape
- [ ] Tests against the real nginx container with a low rate: one user hits 429 while another user is unaffected
- [ ] `docs/gateway.md` notes the ceiling: each nginx instance counts on its own (about N times the setting with N instances). Move the counters to Redis if that becomes a problem
