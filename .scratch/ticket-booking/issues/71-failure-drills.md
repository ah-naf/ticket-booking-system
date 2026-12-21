# 71: Failure drills

**What to build:** The failure cases in the design are proven, not assumed.

**Blocked by:** 70 End-to-end happy path script

**Status:** ready-for-agent

- [ ] Automated drills under the same e2e suite: (1) 50 users race for one seat, exactly one wins; (2) the same SNS message delivered twice causes one booking and one email; (3) a poison message reaches the DLQ after 5 receives, then redrive after a fix processes it; (4) Redis flushed during checkout, holds restored, checkout finishes; (5) payment succeeds after the booking was cancelled, booking rejected and refund issued; (6) Booking Service stopped while payment succeeds, restarted, booking confirmed from the waiting queue message; (7) webhook lost, reconciliation job confirms the booking
- [ ] Each drill has a short description and expected result in `docs/failure-drills.md`
- [ ] `make drills` runs them all and prints pass or fail per drill
