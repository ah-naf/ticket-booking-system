# 11: Event Service: Dockerfile and compose entry

**What to build:** `make up` also starts the Event Service in a container and it answers on its port.

**Blocked by:** 08 Event Service: get event by id

**Status:** ready-for-agent

- [x] Multi-stage Dockerfile under `deploy/docker/` builds a small static binary image, running as a non-root user
- [x] Compose service `event` on port 8081 depends on healthy Postgres, runs migrations on start
- [ ] `curl localhost:8081/healthz` returns 200 after `make up`
- [x] Image build is wired as `make image-event`
