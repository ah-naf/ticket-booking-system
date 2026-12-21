# 60: Gateway: per-user rate limit

**What to build:** A logged-in user cannot hammer the booking endpoints, regardless of how many IPs they use.

**Blocked by:** 18 Gateway: per-IP rate limiting, 57 Gateway: JWT validation and user headers

**Status:** ready-for-agent

- [ ] Second token bucket keyed by user id applied to protected routes, with separate stricter settings for `POST /holds` and `POST /bookings`
- [ ] Over the limit returns 429 with `Retry-After`
- [ ] Tests with a fake clock
