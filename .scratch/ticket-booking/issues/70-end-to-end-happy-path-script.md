# 70: End-to-end happy path script

**What to build:** One command proves the whole system works: search, queue, login, hold, pay, email.

**Blocked by:** 27 Search: index events from `event.created` and `event.updated`, 31 Notification: ticket email on `booking.confirmed`, 42 Booking: Dockerfile and compose entry, 49 Booking: call Payment at checkout, 50 Booking: confirm on `payment.succeeded`, 55 Payment: Dockerfile, compose entry, and Stripe CLI notes, 59 Gateway: queue token enforcement, 11 Event Service: Dockerfile and compose entry, 16 Waiting Room: Dockerfile and compose entry, 29 Search: Dockerfile and compose entry, 33 Notification: Dockerfile and compose entry

**Status:** ready-for-agent

- [ ] `make e2e` starts the stack (or reuses a running one), applies local Terraform, and runs a Go test suite (build tag `e2e`)
- [ ] Steps: admin creates event, search finds it, admin enables waiting room, user joins and is admitted, user holds a seat, starts checkout, fake webhook triggers success, booking becomes `confirmed`, email appears in the Floci SES store, seat map shows `booked`
- [ ] Each step prints what it checked. Failure shows which step
- [ ] Runs in under 3 minutes on a laptop
