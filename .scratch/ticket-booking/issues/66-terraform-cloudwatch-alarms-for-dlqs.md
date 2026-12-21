# 66: Terraform: CloudWatch alarms for DLQs

**What to build:** A message in any dead-letter queue raises an alarm.

**Blocked by:** 20 Terraform: messaging module (SNS, SQS, DLQs)

**Status:** ready-for-agent

- [ ] Alarm per DLQ on visible messages above 0, and per main queue on age of oldest message above a configurable threshold
- [ ] Alarms notify an SNS alert topic (email subscription is a variable)
- [ ] `docs/runbook-dlq.md` explains how to inspect a DLQ message and how to redrive to the source queue (AWS CLI command included)
- [ ] Passes `terraform validate` and `plan`
