# Waiting Room Service

Keeps one queue per event in a Redis sorted set, `queue:{event_id}`, ordered by arrival time.

## Endpoints

| Method | Path | Response |
|---|---|---|
| POST | `/queue/{event_id}/join` | `{"state":"waiting","position":N}`. Joining again keeps the original place. |
| GET | `/queue/{event_id}/status` | `{"state":"waiting","position":N}`, or `{"state":"none"}` if not queued. |
| GET | `/healthz` | Health check. |

`position` starts at 1. Both queue endpoints need the `X-User-Id` header (at most 128 bytes), otherwise they return 401. `event_id` must be a positive integer, otherwise 404.

The service trusts `X-User-Id`, so only the gateway may reach it.

## Configuration

| Variable | Default |
|---|---|
| `WAITINGROOM_REDIS_ADDR` | `localhost:6379` |
| `WAITINGROOM_ADDR` | `:8086` |

## Run

```bash
make up
go run ./services/waitingroom/cmd
```
