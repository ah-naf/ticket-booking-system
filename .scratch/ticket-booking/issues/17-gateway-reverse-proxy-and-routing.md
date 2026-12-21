# 17: Gateway: reverse proxy and routing

**What to build:** Clients call one address and requests reach the right service by path. The real client IP and a request id travel with each request.

**Blocked by:** 03 Shared service bootstrap (`pkg/service`)

**Status:** ready-for-agent

- [ ] New service under `services/gateway/` using the standard library `httputil.ReverseProxy`
- [ ] Routing table in config: `/events/**` to Event, `/queue/**` to Waiting Room, plus placeholders for the other services. Unknown path returns 404 in the standard error shape
- [ ] Request id header is created if missing and passed on
- [ ] `X-Forwarded-For` handling: trust it only when the request comes from a configured trusted proxy range, else use the socket address
- [ ] Hop-by-hop headers handled correctly. Upstream down returns 502 with the standard error shape
- [ ] Table-driven tests with fake upstreams (`httptest`)
