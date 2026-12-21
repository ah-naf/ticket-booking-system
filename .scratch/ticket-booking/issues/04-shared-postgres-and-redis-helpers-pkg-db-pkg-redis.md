# 04: Shared Postgres and Redis helpers (`pkg/db`, `pkg/redis`)

**What to build:** Services connect to Postgres and Redis, run their own migrations, and tests get a throwaway real database with one function call.

**Blocked by:** 02 Docker Compose base stack, 03 Shared service bootstrap (`pkg/service`)

**Status:** ready-for-agent

- [ ] `pkg/db` opens a `pgx` pool from config, with ping on startup and close on shutdown
- [ ] Migration runner using `goose`: each service owns a `migrations/` folder and runs them into its own Postgres schema (`event`, `booking`, `payment`, `notification`)
- [ ] Bootstrap SQL under `deploy/docker/postgres/` creates the schemas and one login role per service, each allowed on its own schema only. Verified: the `event` role cannot `SELECT` from `booking.*`
- [ ] Test helper starts a Postgres container with `testcontainers-go`, applies a service's migrations, and returns a pool
- [ ] `pkg/redis` wraps `go-redis`, with a helper to register and run Lua scripts
- [ ] A sample test proves both helpers work end to end
