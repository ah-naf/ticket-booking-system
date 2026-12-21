# 56: Compose: Keycloak with imported realm

**What to build:** `make up` starts Keycloak with a ready realm, and a developer can log in as a test user and as an admin.

**Blocked by:** 02 Docker Compose base stack

**Status:** ready-for-agent

- [ ] Compose service `keycloak` on port 8180 using its own schema `keycloak` in Postgres
- [ ] Realm export committed and imported on start: realm `ticketing`, public client `web` (PKCE), roles `user` and `admin`, two seeded users (`user1`, `admin1`) with documented local passwords
- [ ] Brute-force detection enabled in the realm
- [ ] `docs/auth-local.md` shows how to get an access token with `curl` (password grant enabled for the dev client only) and how to decode it
