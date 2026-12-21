# 65: Terraform: IAM and SES module

**What to build:** Each service can only touch its own queues and topics, and can send mail only if it is Notification.

**Blocked by:** 20 Terraform: messaging module (SNS, SQS, DLQs)

**Status:** ready-for-agent

- [ ] One IAM role per service with least-privilege policies: Event publishes to its topics only; Booking, Payment, Search, Notification consume only from their own queues; Notification may use SES; outbox relays publish to their own topics only
- [ ] SES domain or email identity for the sender address
- [ ] Policies built from the lists in `docs/contracts.md` so they cannot drift (single variable map)
- [ ] Passes `terraform validate` and `plan`. A comment table in the module README shows service, allowed actions, resources
