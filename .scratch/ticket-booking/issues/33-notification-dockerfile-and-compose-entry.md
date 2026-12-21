# 33: Notification: Dockerfile and compose entry

**What to build:** `make up` also starts the Notification Service.

**Blocked by:** 31 Notification: ticket email on `booking.confirmed`

**Status:** ready-for-agent

- [ ] Dockerfile and compose service `notification` on port 8085, depends on healthy Postgres and Floci
- [ ] Health check endpoint answers after `make up`
- [ ] `make image-notification` builds the image
