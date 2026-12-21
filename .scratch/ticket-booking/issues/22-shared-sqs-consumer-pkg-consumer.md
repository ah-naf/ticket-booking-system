# 22: Shared SQS consumer (`pkg/consumer`)

**What to build:** A service can handle messages from a queue safely: one at a time per message, duplicates ignored, failures retried, bad messages end up in the DLQ.

**Blocked by:** 04 Shared Postgres and Redis helpers (`pkg/db`, `pkg/redis`), 06 Message contracts (`pkg/contracts`), 20 Terraform: messaging module (SNS, SQS, DLQs)

**Status:** ready-for-agent

- [ ] Long-poll loop (`WaitTimeSeconds` 20, batch up to 10) with a bounded worker pool
- [ ] Handler signature receives the decoded envelope and an open database transaction. The helper inserts into `processed_messages(message_id)` in that same transaction. A duplicate message id is acknowledged without calling the handler
- [ ] Message is deleted only after the handler returns success and the transaction commits
- [ ] Handler error leaves the message in the queue. After 5 receives it lands in the DLQ (verified against Floci)
- [ ] Graceful shutdown finishes in-flight messages
- [ ] Tests: success, duplicate, handler error then retry, poison message to DLQ
