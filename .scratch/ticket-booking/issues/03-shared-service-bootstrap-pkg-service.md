# 03: Shared service bootstrap (`pkg/service`)

**What to build:** Every Go service starts the same way: reads config from environment, logs JSON, answers health checks, and shuts down cleanly. New services copy nothing, they call one function.

**Blocked by:** 01 Repo skeleton and Makefile

**Status:** ready-for-agent

- [ ] Uses only the standard library `net/http` with `http.ServeMux` patterns like `GET /events/{id}`. No third-party router
- [ ] Config loader reads environment variables into a struct, fails fast with a clear message when a required variable is missing
- [ ] `log/slog` JSON logger with a request id included in every request log line
- [ ] Middleware (plain `func(http.Handler) http.Handler`): request id, access log, panic recovery that returns a JSON 500
- [ ] `GET /healthz` returns 200 `{"status":"ok"}`
- [ ] Graceful shutdown on SIGINT and SIGTERM: in-flight requests finish within a configurable timeout
- [ ] Standard JSON error shape `{"error":{"code":"...","message":"..."}}` with a helper to write it
- [ ] Unit tests cover config loading, middleware order, and the error helper
