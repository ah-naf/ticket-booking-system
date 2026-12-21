# 21: Shared outbox (`pkg/outbox`)

**What to build:** A service can save a business change and its event in one transaction, and the event is later published to SNS exactly as written, at least once.

**Blocked by:** 04 Shared Postgres and Redis helpers (`pkg/db`, `pkg/redis`), 06 Message contracts (`pkg/contracts`), 20 Terraform: messaging module (SNS, SQS, DLQs)

**Status:** ready-for-agent

- [ ] Migration helper adds an `outbox` table (id, topic, key, payload, created_at, published_at) with a partial index on unpublished rows
- [ ] `Insert(tx, topic, key, payload)` writes inside the caller's transaction
- [ ] Relay loop polls with `FOR UPDATE SKIP LOCKED`, publishes up to 10 per call with SNS `PublishBatch`, sets `published_at`. Poll interval configurable (default 200 ms)
- [ ] Test: transaction rollback leaves no outbox row
- [ ] Test: relay crash after publish and before marking leads to a second publish (at-least-once), and two relays never publish the same row at the same moment
- [ ] Test: SNS unavailable leaves rows unpublished, publishing resumes when SNS returns
- [ ] Uses Floci for SNS in integration tests
