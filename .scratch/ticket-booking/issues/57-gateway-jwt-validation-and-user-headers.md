# 57: Gateway: JWT validation and user headers

**What to build:** Protected routes need a valid login token, and services receive a trusted user id.

**Blocked by:** 17 Gateway: reverse proxy and routing, 56 Compose: Keycloak with imported realm

**Status:** ready-for-agent

- [ ] Validates `Authorization: Bearer` tokens: signature via the realm's JWKS (cached, refreshed on unknown key id), `exp`, `iss`, `aud`. Library: `coreos/go-oidc` or standard library only (decide and note why)
- [ ] Route table marks routes public or protected. Public: `GET /events/{id}`, `GET /search`, `GET /events/{id}/seats`. All else protected. Invalid or missing token returns 401
- [ ] For protected routes the gateway removes every incoming `X-User-*` header and sets `X-User-Id` (the `sub` claim) and `X-User-Roles`
- [ ] Services under test reject direct calls without `X-User-Id` where required (documented; network isolation is an infra concern)
- [ ] Tests: expired, wrong audience, tampered signature, key rotation
