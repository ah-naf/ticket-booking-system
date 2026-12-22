# 06: Message contracts (`pkg/contracts`)

**What to build:** Every service agrees on the shape of every event before any service sends one. Services can then be built and tested independently.

**Blocked by:** 01 Repo skeleton and Makefile

**Status:** ready-for-agent

- [x] Go types for the envelope: `message_id` (UUID), `type`, `occurred_at`, `payload`
- [x] Payload types for: `event.created`, `event.updated`, `payment.succeeded`, `payment.failed`, `booking.confirmed`, `booking.cancelled`, `booking.rejected`, `user.registered`, `user.updated`. Booking events carry `user_id` and never an email
- [x] `docs/contracts.md` lists each event: producer, consumers, SNS topic name (hyphenated, for example `event-created`), queue names, partition key (`booking_id`, `event_id`, `user_id`), one JSON example each
- [x] Encode and decode helpers with round-trip tests. Unknown fields are ignored, missing required fields return an error
- [x] Maximum message size check (256 KB) with a test
