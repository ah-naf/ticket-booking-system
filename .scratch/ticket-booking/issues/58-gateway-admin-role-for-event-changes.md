# 58: Gateway: admin role for event changes

**What to build:** Only admins can create or change events.

**Blocked by:** 57 Gateway: JWT validation and user headers, 07 Event Service: create event with seat layout

**Status:** ready-for-agent

- [ ] `POST /events` and `PUT /events/{id}` require role `admin`. A normal user gets 403, no token gets 401
- [ ] Admin config routes of the Waiting Room (`PUT /queue/{id}/config`) also require `admin`
- [ ] Tests through the gateway with both seeded users
