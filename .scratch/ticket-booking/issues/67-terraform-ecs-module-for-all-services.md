# 67: Terraform: ECS module for all services

**What to build:** Every container in the system is described as code, with at least two copies of stateless services.

**Blocked by:** 11 Event Service: Dockerfile and compose entry, 16 Waiting Room: Dockerfile and compose entry, 19 Gateway: Dockerfile and compose entry, 29 Search: Dockerfile and compose entry, 33 Notification: Dockerfile and compose entry, 42 Booking: Dockerfile and compose entry, 55 Payment: Dockerfile, compose entry, and Stripe CLI notes, 61 Keycloak sync worker, 62 Terraform: data stores module, 64 Terraform: load balancer module, 65 Terraform: IAM and SES module

**Status:** ready-for-agent

- [ ] Module creates an ECS cluster, a task definition and service per container: event, booking, payment, search, notification, waitingroom, gateway, usersync, keycloak
- [ ] Desired count 2 for stateless services (gateway, event, booking, payment, search, notification, waitingroom), 1 for `usersync`
- [ ] Environment variables and secrets wired from outputs of the other modules. Task roles from the IAM module
- [ ] Gateway and Keycloak services register in the load balancer target groups
- [ ] Passes `terraform validate` and `plan`. Applies on Floci as far as supported. Result noted in `docs/floci-support.md`
