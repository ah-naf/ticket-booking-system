# 58: Gateway: admin role for event changes

**What to build:** Only admins can create or change events.

**Blocked by:** 57 Gateway: JWT validation and user headers, 07 Event Service: create event with seat layout

**Status:** ready-for-agent

- [ ] `POST /events` and `PUT /events/{id}` require role `admin`: nginx calls authz with a role requirement, authz checks the `roles` claim. A normal user gets 403, no token gets 401, both in the standard error shape
- [ ] Admin config route of the Waiting Room (`PUT /queue/{id}/config`) also requires `admin`
- [ ] Tests through the gateway with both seeded users (`user1` gets 403, `admin1` succeeds)
