# 18: Gateway: per-IP rate limiting

**What to build:** One address cannot flood the system. After the limit, it receives a clear 429.

**Blocked by:** 17 Gateway: reverse proxy and routing

**Status:** ready-for-agent

- [ ] Token bucket per client IP, in memory, config: rate and burst
- [ ] Over the limit returns 429 with `Retry-After` and the standard error shape
- [ ] Stale buckets are cleaned up (test shows memory does not grow without bound)
- [ ] Limit keys use the client IP resolved by the proxy ticket, not the raw header
- [ ] Tests with a fake clock
