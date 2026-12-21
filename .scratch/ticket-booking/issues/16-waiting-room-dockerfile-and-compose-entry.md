# 16: Waiting Room: Dockerfile and compose entry

**What to build:** `make up` also starts the Waiting Room.

**Blocked by:** 14 Waiting Room: status returns token when admitted

**Status:** ready-for-agent

- [ ] Dockerfile and compose service `waitingroom` on port 8086 depending on healthy Redis
- [ ] `curl localhost:8086/healthz` returns 200 after `make up`
- [ ] `make image-waitingroom` builds the image
