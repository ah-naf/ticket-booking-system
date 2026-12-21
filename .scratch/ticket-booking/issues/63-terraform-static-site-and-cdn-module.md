# 63: Terraform: static site and CDN module

**What to build:** The static site bucket and the CDN rules from the design exist as code.

**Blocked by:** 05 Floci and Terraform smoke test

**Status:** ready-for-agent

- [ ] Module with an S3 bucket (private) and a CloudFront distribution with origin access to it
- [ ] Second origin: the load balancer, for `/api/*` and `/auth/*`
- [ ] Cache behaviours match the design: `/assets/*` long cache; `GET /events/*` and `/search` honour origin `Cache-Control`; `/queue/*`, `/holds`, `/bookings`, `/auth/*`, `/webhooks/*` never cached with all headers forwarded; seat map never cached
- [ ] Origin request header `X-Origin-Verify` with a generated secret
- [ ] Passes `terraform validate` and `plan`. Applies on Floci as far as `docs/floci-support.md` allows
