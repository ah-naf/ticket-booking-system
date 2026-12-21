# 01: Repo skeleton and Makefile

**What to build:** A developer clones the repo, runs one command, and sees all code build and test green. The repo has the agreed layout so every later ticket knows where its code goes.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] Single `go.mod` at repo root, Go 1.22 or newer (needed for method and wildcard patterns in `net/http`)
- [ ] Directories exist with a short `README.md` each: `services/` (one folder per service, each with `cmd/` and `internal/`), `pkg/`, `deploy/terraform/`, `deploy/docker/`, `docs/`
- [ ] `make build`, `make test`, `make lint` (`go vet` + `gofmt -l` check) all run and pass on the empty skeleton
- [ ] Root `README.md` explains the project in 10 lines and links to `ARCHITECTURE.md` and `.scratch/ticket-booking/issues/README.md`
- [ ] `.gitignore` covers Go build output, `.env`, Terraform state
