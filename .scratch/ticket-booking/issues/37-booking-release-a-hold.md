# 37: Booking: release a hold

**What to build:** A user who changes their mind frees the seat for others immediately.

**Blocked by:** 36 Booking: hold a seat

**Status:** ready-for-agent

- [ ] `DELETE /holds/{seat_id}?event_id=` deletes the Redis key only if its value equals the caller (Lua script, atomic)
- [ ] Deleting someone else's hold returns 403 and leaves it in place. Deleting a missing hold returns 204
- [ ] Tests include the race: hold expires and another user holds, then the first user's release does not remove the second hold
