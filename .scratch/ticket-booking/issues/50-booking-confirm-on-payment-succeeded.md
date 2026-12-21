# 50: Booking: confirm on `payment.succeeded`

**What to build:** After a successful payment the seat becomes the user's, atomically, and the system announces it.

**Blocked by:** 06 Message contracts (`pkg/contracts`), 21 Shared outbox (`pkg/outbox`), 22 Shared SQS consumer (`pkg/consumer`), 39 Booking: start checkout (create pending booking)

**Status:** ready-for-agent

- [ ] Consumer for `booking-payments-q` handles `payment.succeeded`
- [ ] One transaction: booking `pending` to `confirmed`, seat `available` to `booked`, outbox row `booking.confirmed` (with user id, event name, seat labels)
- [ ] After commit, delete the Redis hold with the owner-checked script. Failure to delete does not fail the message
- [ ] Duplicate message changes nothing and publishes nothing
- [ ] Test: publish a contract message directly, booking confirmed, seat booked, outbox row present
