# 20: Terraform: messaging module (SNS, SQS, DLQs)

**What to build:** One `terraform apply` creates every topic and queue the system needs on Floci, with dead-letter queues and alarms-ready settings.

**Blocked by:** 05 Floci and Terraform smoke test

**Status:** ready-for-agent

- [ ] Module under `deploy/terraform/modules/messaging/` plus an environment root under `deploy/terraform/envs/local/` pointing at Floci
- [ ] SNS topics: `event-created`, `event-updated`, `payment-succeeded`, `payment-failed`, `booking-confirmed`, `booking-cancelled`, `booking-rejected`, `user-registered`, `user-updated`
- [ ] SQS queues: `booking-inventory-q`, `search-index-q`, `booking-payments-q`, `payment-refunds-q`, `notification-q`, each with a `-dlq` queue, `maxReceiveCount = 5`, retention 14 days, visibility timeout 60 s, long polling 20 s
- [ ] Subscriptions use raw message delivery. Queues and topics as in `docs/contracts.md`
- [ ] Payment and booking flow queues are FIFO if Floci supports it. If not, standard queues locally with a note in `docs/floci-support.md`
- [ ] `make tf-local-apply` and `make tf-local-destroy` work. Output lists queue URLs and topic ARNs, written to a local env file the services read
- [ ] Verified with the AWS CLI: publish to `event-created` and receive the message from `booking-inventory-q` and `search-index-q`
