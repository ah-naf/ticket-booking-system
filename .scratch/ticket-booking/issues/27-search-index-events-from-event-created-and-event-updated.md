# 27: Search: index events from `event.created` and `event.updated`

**What to build:** A new or changed event becomes searchable within seconds, with no manual step.

**Blocked by:** 22 Shared SQS consumer (`pkg/consumer`), 23 Event Service: publish `event.created` and `event.updated`, 25 Search: index mapping, upsert and delete

**Status:** ready-for-agent

- [ ] Consumer reads `search-index-q` using `pkg/consumer`, upserts the document with the message's version
- [ ] Duplicate and out-of-order messages leave the newest version in the index (tests)
- [ ] Malformed message goes to the DLQ after retries, and the consumer continues with the next message
- [ ] Integration test: publish `event.created` to SNS (Floci), search returns the event within 5 seconds
