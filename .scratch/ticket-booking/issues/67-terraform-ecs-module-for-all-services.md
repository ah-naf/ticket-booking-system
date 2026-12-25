# 67: Terraform: ECS module for all services

**What to build:** Every container in the system is described as code, with at least two copies of stateless services. Each service scales up and down on its own.

**Blocked by:** 20 Terraform: messaging module (SNS, SQS, DLQs), 11 Event Service: Dockerfile and compose entry, 57 Gateway: JWT validation and user headers, 16 Waiting Room: Dockerfile and compose entry, 19 Gateway: Dockerfile and compose entry, 29 Search: Dockerfile and compose entry, 33 Notification: Dockerfile and compose entry, 42 Booking: Dockerfile and compose entry, 55 Payment: Dockerfile, compose entry, and Stripe CLI notes, 61 Keycloak sync worker, 62 Terraform: data stores module, 64 Terraform: load balancer module, 65 Terraform: IAM and SES module

**Status:** ready-for-agent

- [ ] Module creates an ECS cluster, a task definition and service per container: event, booking, payment, search, notification, waitingroom, gateway (nginx plus an authz sidecar container in the same task), usersync, keycloak
- [ ] Minimum count 2 for stateless services (gateway, event, booking, payment, search, notification, waitingroom) and keycloak, 1 for `usersync`
- [ ] Per-service auto scaling (ECS service auto scaling), minimum and maximum per service from one variable map, never below the minimum count above
- [ ] Gateway: target tracking on ALB request count per target and on CPU. The authz sidecar is in the same task, so it scales with it
- [ ] Event, Booking, Search, Waiting Room, Payment: target tracking on average CPU (they sit behind the gateway, not the load balancer, so there is no request-count metric)
- [ ] Services that consume a queue (Booking on `booking-payments-q`, Search on `search-index-q`, Notification on `notification-q`) get a second policy driven by that queue's visible message count, so a backlog adds consumers even when CPU is low. Thresholds are variables
- [ ] Not auto scaled: `usersync` (fixed 1) and Keycloak (fixed 2, count is a variable)
- [ ] Scale-in is slower than scale-out (longer cooldown) so a short lull in a sale does not remove capacity
- [ ] The maximum for Booking and Payment is set so tasks times the database connection pool size stays under the Postgres connection limit (stated in the module README)
- [ ] The module README has a table: service, scaling signal, minimum, maximum
- [ ] Environment variables and secrets wired from outputs of the other modules. Task roles from the IAM module
- [ ] Gateway and Keycloak services register in the load balancer target groups
- [ ] Passes `terraform validate` and `plan`. Applies on Floci as far as supported. Result noted in `docs/floci-support.md`
