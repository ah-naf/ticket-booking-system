# 18: Gateway: per-IP rate limiting

**What to build:** One address cannot flood the system. After the limit, it receives a clear 429.

**Blocked by:** 17 Gateway: nginx reverse proxy and routing

**Status:** ready-for-agent

- [ ] `limit_req_zone` keyed on the client IP resolved by ticket 17. Rate and burst from config
- [ ] Over the limit returns 429 with `Retry-After` and the standard error shape
- [ ] The zone has a fixed memory size and nginx evicts the oldest entries, so memory cannot grow without bound (stated in `docs/gateway.md`)
- [ ] Limit key is the resolved client IP, not the raw header: a spoofed `X-Forwarded-For` from an untrusted peer shares the socket IP's bucket (test)
- [ ] `/healthz` is not limited
- [ ] Tests against the real nginx container with a low rate: burst allowed, then 429, then allowed again after waiting. Two IPs have separate buckets
- [ ] `docs/gateway.md` notes the ceiling: each nginx instance counts on its own, so with N instances the effective limit is about N times the setting. The CDN WAF rule is the main per-IP defence
