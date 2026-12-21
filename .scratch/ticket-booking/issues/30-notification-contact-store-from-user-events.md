# 30: Notification: contact store from user events

**What to build:** The system knows each user's email and phone without calling the identity provider, and keeps them current from events.

**Blocked by:** 22 Shared SQS consumer (`pkg/consumer`), 06 Message contracts (`pkg/contracts`)

**Status:** ready-for-agent

- [ ] New service under `services/notification/` using the shared bootstrap and schema `notification`
- [ ] Table `user_contact` (user_id, email, phone, channel preferences, updated_at)
- [ ] Consumer for `user.registered` and `user.updated` messages from `notification-q` upserts the row. Older updates never overwrite newer ones
- [ ] Test: duplicate and out-of-order messages leave the right data
- [ ] Internal lookup function used by later tickets. No HTTP endpoint
