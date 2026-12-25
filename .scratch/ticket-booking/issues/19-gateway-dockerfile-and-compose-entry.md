# 19: Gateway: Dockerfile and compose entry

**What to build:** `make up` starts the gateway and `curl localhost:8080/events/1` reaches the Event Service through it.

**Blocked by:** 17 Gateway: nginx reverse proxy and routing

**Status:** ready-for-agent

- [ ] Dockerfile under `deploy/docker/` based on a non-root nginx image (`nginxinc/nginx-unprivileged`). Config rendered from the template at start, upstream addresses from environment variables
- [ ] Compose service `gateway` on port 8080. nginx stays on 8080 in the container (non-root image); to serve port 80, publish `80:8080`
- [ ] The gateway starts even when some upstream hosts are not running yet (for example Search, Booking). Only those routes return 502. nginx must not crash on an unresolvable host name
- [ ] Through the gateway: `GET /events/{id}` and `POST /queue/{event}/join` work (the Waiting Room join still needs `X-User-Id` set by hand until ticket 57)
- [ ] `curl localhost:8080/healthz` returns 200
- [ ] `make image-gateway` builds the image
