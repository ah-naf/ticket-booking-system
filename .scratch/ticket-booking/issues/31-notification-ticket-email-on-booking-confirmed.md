# 31: Notification: ticket email on `booking.confirmed`

**What to build:** When a booking is confirmed, the user receives an email with the ticket details, once only, even if the message arrives twice.

**Blocked by:** 30 Notification: contact store from user events, 06 Message contracts (`pkg/contracts`), 22 Shared SQS consumer (`pkg/consumer`)

**Status:** ready-for-agent

- [ ] Consumer handles `booking.confirmed`: loads contact by `user_id`, renders a text and HTML template with event name, seat labels, time, booking id, sends through SES on Floci
- [ ] Table `notification` with unique `dedupe_key` (booking id and type), status `queued/sent/failed`, attempts, last error
- [ ] Duplicate message sends one email (test)
- [ ] Contact row missing: message is retried later, then goes to the DLQ after 5 receives
- [ ] Provider error: status `failed`, attempts incremented, message retried by the queue
- [ ] Test verifies the sent email through the Floci SES API. Does not depend on the Booking Service: the test publishes the contract message itself
