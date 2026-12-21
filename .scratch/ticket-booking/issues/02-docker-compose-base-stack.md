# 02: Docker Compose base stack

**What to build:** A developer runs `make up` and gets Postgres, Redis, and the Floci AWS emulator running locally, healthy, with one command to stop and wipe them.

**Blocked by:** 01 Repo skeleton and Makefile

**Status:** ready-for-agent

- [ ] `docker-compose.yml` at repo root starts `postgres`, `redis`, `floci` (image `floci/floci`, port 4566)
- [ ] Every container has a health check. `docker compose ps` shows all `healthy` within 60 seconds
- [ ] `make up`, `make down`, `make reset` (down plus delete volumes) exist
- [ ] Configuration comes from a committed `.env.example`. Real `.env` is git-ignored
- [ ] `aws --endpoint-url http://localhost:4566 sqs list-queues` returns a valid empty response
- [ ] Ports documented in the root README: Postgres 5432, Redis 6379, Floci 4566
