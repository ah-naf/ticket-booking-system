# 30: Notification: contact store from user events

**What to build:** The system knows each user's email and phone without calling the identity provider, and keeps them current from events.

**Blocked by:** 22 Shared SQS consumer (`pkg/consumer`), 06 Message contracts (`pkg/contracts`)

**Status:** done

- [x] New service under `services/notification/` using the shared bootstrap and schema `notification`
- [x] Table `user_contact` (user_id, email, phone, channel preferences, updated_at)
- [x] Consumer for `user.registered` and `user.updated` messages from `notification-q` upserts the row. Older updates never overwrite newer ones
- [x] Test: duplicate and out-of-order messages leave the right data
- [x] Internal lookup function used by later tickets. No HTTP endpoint
