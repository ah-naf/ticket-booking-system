# 61: Keycloak sync worker

**What to build:** Contact details of new and changed users reach the Notification Service, and a missed event gets repaired.

**Blocked by:** 20 Terraform: messaging module (SNS, SQS, DLQs), 21 Shared outbox (`pkg/outbox`), 56 Compose: Keycloak with imported realm

**Status:** ready-for-agent

- [ ] Small Go service under `services/usersync/` (no Java plugin needed)
- [ ] Every minute reads users created or changed since the last run from the Keycloak admin API and publishes `user.registered` or `user.updated` through the shared outbox (its own small schema) with key `user_id`
- [ ] Daily full-sync mode compares all users and republishes (safe: consumers ignore older versions)
- [ ] Remembers its last position across restarts
- [ ] Test with a fake admin API: new user, changed email, restart without losing position
- [ ] Dockerfile and compose entry included (`usersync`)
