# 57: Gateway: JWT validation and user headers

**What to build:** Protected routes need a valid login token, and services receive a trusted user id. nginx asks a small Go service, `authz`, about every protected request (`auth_request`). nginx proxies. authz only decides.

**Blocked by:** 03 Shared service bootstrap (`pkg/service`), 17 Gateway: nginx reverse proxy and routing, 56 Compose: Keycloak with imported realm

**Status:** ready-for-agent

- [ ] New service `services/authz/` using the shared bootstrap, port 8087. Internal only: never routed by nginx to the outside
- [ ] `GET /authz` validates `Authorization: Bearer`: signature via the realm's JWKS (cached, refreshed on unknown key id), `exp`, `iss`, `aud`. Library: `coreos/go-oidc` or standard library only (decide and note why in the service README)
- [ ] Valid token: 200 with headers `X-User-Id` (the `sub` claim) and `X-User-Roles`. Missing or invalid token: 401
- [ ] The nginx route table marks each route public or protected. Public: `GET /events/{id}`, `GET /search`, `GET /events/{id}/seats`. A route not marked public is protected (fail closed). 401 is returned in the standard error shape
- [ ] On every route nginx removes all incoming `X-User-*` headers. On protected routes it then sets `X-User-Id` and `X-User-Roles` from the authz answer (`auth_request_set`)
- [ ] authz down, slow, or erroring: nginx returns 503 in the standard error shape and forwards nothing. Short timeout
- [ ] authz answers only 200, 401, or 403, because nginx turns any other status from an `auth_request` into a 500
- [ ] Services under test reject direct calls without `X-User-Id` where required (documented; network isolation is an infra concern)
- [ ] Unit tests for authz: expired, wrong issuer, wrong audience, tampered signature, key rotation
- [ ] Integration test (nginx container, authz, fake upstream): valid token reaches the upstream with the user headers, no token gets 401, a client-sent `X-User-Id` never reaches the upstream on public or protected routes, authz stopped gives 503
- [ ] Dockerfile, compose service `authz` (the gateway depends on it), `make image-authz`. `docs/gateway.md` updated
