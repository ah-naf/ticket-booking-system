# 64: Terraform: load balancer module

**What to build:** The load balancer routes login traffic to Keycloak and everything else to the gateway, with health checks.

**Blocked by:** 05 Floci and Terraform smoke test

**Status:** ready-for-agent

- [ ] Module with an Application Load Balancer, two target groups (gateway, Keycloak), listener rules: `/auth/*` to Keycloak, default to gateway
- [ ] Listener rule rejects requests lacking the correct `X-Origin-Verify` header with 403
- [ ] Health checks: `/healthz` for the gateway, Keycloak ready path for Keycloak. Deregistration delay set for connection draining
- [ ] Passes `terraform validate` and `plan`. Applies on Floci as far as supported
