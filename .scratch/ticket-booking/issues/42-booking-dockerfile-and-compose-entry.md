# 42: Booking: Dockerfile and compose entry

**What to build:** `make up` also starts the Booking Service.

**Blocked by:** 38 Booking: seat map shows held and pending seats, 40 Booking: get booking

**Status:** ready-for-agent

- [ ] Dockerfile and compose service `booking` on port 8082, depends on healthy Postgres, Redis, Floci
- [ ] Gateway route for `/holds`, `/bookings`, and `/events/{id}/seats` added. Works through port 8080 (with `X-User-Id` set by hand until auth arrives)
- [ ] `make image-booking` builds the image
