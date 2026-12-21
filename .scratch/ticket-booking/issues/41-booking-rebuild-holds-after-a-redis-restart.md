# 41: Booking: rebuild holds after a Redis restart

**What to build:** If Redis loses its data, seats in checkout stay protected and checkout can still finish.

**Blocked by:** 39 Booking: start checkout (create pending booking)

**Status:** ready-for-agent

- [ ] On startup, for every booking with status `pending` younger than its hold window, recreate `hold:{event}:{seat}` for the booking's user with the remaining time
- [ ] Does not overwrite a hold that already exists
- [ ] Test: create pending booking, flush Redis, restart service logic, hold exists again and another user cannot hold the seat
- [ ] Logs how many holds were restored
