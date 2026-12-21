# 19: Gateway: Dockerfile and compose entry

**What to build:** `make up` starts the gateway and `curl localhost:8080/events/1` reaches the Event Service through it.

**Blocked by:** 17 Gateway: reverse proxy and routing

**Status:** ready-for-agent

- [ ] Dockerfile and compose service `gateway` on port 8080, upstream addresses from environment variables
- [ ] Through the gateway: `GET /events/{id}` and `POST /queue/{event}/join` work (the Waiting Room join still needs `X-User-Id` set by hand until auth arrives)
- [ ] `make image-gateway` builds the image
