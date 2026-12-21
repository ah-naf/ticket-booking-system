# 68: Event Service: invalidate CDN cache after update

**What to build:** A changed event page shows the new data quickly, not after the full cache time.

**Blocked by:** 09 Event Service: update event, 63 Terraform: static site and CDN module

**Status:** ready-for-agent

- [ ] After a successful `PUT /events/{id}`, call CloudFront `CreateInvalidation` for `/events/{id}` (path configurable)
- [ ] Invalidation failure is logged and does not fail the update (test)
- [ ] Disabled when the distribution id config is empty (local default)
- [ ] Test with a fake invalidation client
