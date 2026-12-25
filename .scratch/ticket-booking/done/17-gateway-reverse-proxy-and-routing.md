# 17: Gateway: nginx reverse proxy and routing

**What to build:** Clients call one address and nginx sends each request to the right service by path. The real client IP and a request id travel with each request. No custom proxy code.

**Blocked by:** 01 Repo skeleton and Makefile

**Status:** done

- [x] nginx config under `deploy/nginx/` as a template, upstream addresses read from environment variables. Each service accepts one or more addresses
- [x] Routing table in config: `/events/**` to Event, `/queue/**` to Waiting Room, `/events/{id}/seats`, `/holds`, `/bookings` to Booking, `/search` to Search, `/webhooks/stripe` to Payment. Services that do not exist yet are placeholders. Unknown path returns 404 in the standard error shape
- [x] `/internal/**` is never routed: always 404 (test)
- [x] `GET /healthz` is answered by nginx itself with 200 `{"status":"ok"}` (used by the load balancer)
- [x] Request id: keep an incoming `X-Request-Id`, else create one. Passed to the upstream and returned in the response
- [x] Client IP: `X-Forwarded-For` is trusted only from configured trusted proxy ranges (`set_real_ip_from`), else the socket address is used (test with a trusted and an untrusted peer)
- [x] Upstream down or timing out returns 502 or 504 in the standard error shape. Connect and read timeouts set. Passive health check (`max_fails`, `fail_timeout`) takes a bad instance out of rotation. `POST` is never retried on another instance
- [x] Tests: Go test starts the nginx image with `testcontainers-go` and fake upstreams (`httptest`). Table-driven routes. The rendered config also passes `nginx -t`
- [x] `docs/gateway.md` explains the request flow, the route table, and how to add a route
