# Waiting Room Service

Keeps one queue per event in a Redis sorted set, `queue:{event_id}`, ordered by arrival time.

## Endpoints

| Method | Path | Response |
|---|---|---|
| POST | `/queue/{event_id}/join` | `{"state":"waiting","position":N}`. Joining again keeps the original place. An admitted user gets the `admitted` response and is not queued again. If the waiting room is off for the event: 409 `queue_not_enabled`. |
| GET | `/queue/{event_id}/status` | `{"state":"waiting","position":N}`, the `admitted` response, or `{"state":"none"}`. |
| PUT | `/queue/{event_id}/config` | 204. Turns the waiting room on or off. Admin only, see below. |
| GET | `/internal/queue/{event_id}/enabled` | `{"enabled":bool}`. For other services, not exposed through the gateway. |
| GET | `/healthz` | Health check. |

`position` starts at 1. The join and status endpoints need the `X-User-Id` header (at most 128 bytes), otherwise they return 401. `event_id` must be a positive integer, otherwise 404.

The service trusts `X-User-Id`, so only the gateway may reach it.

The `admitted` response is `{"state":"admitted","token":"...","expires_at":"..."}`. The token is a JWT (HS256) with claims `event_id`, `user_id` and `exp`. It expires when the admission does, and polling does not extend it.

## Waiting room per event

The waiting room is off for every event until it is turned on:

```bash
curl -X PUT localhost:8086/queue/1/config -d '{"enabled":true,"rate_per_minute":500}'
curl -X PUT localhost:8086/queue/1/config -d '{"enabled":false}'
```

`enabled` is required. `rate_per_minute` is required when `enabled` is true, from 1 to 100000. Anything else returns 400 `invalid_config`, and a body that is not JSON returns 400 `invalid_json`.

The config route requires the `admin` role, which the gateway enforces (ticket 58). The service itself does not check, so anyone who can reach it directly can change the config.

The config is the Redis hash `waitingroom:config` (event id to rate). Losing the Redis data turns every waiting room off.

## Configuration

| Variable | Default |
|---|---|
| `WAITINGROOM_TOKEN_SECRET` | required, at least 32 bytes. The authz service (part of the gateway) needs the same value. |
| `WAITINGROOM_REDIS_ADDR` | `localhost:6379` |
| `WAITINGROOM_ADDR` | `:8086` |

## Admission

A worker runs every second and admits the earliest users of each queue, up to the event's `rate_per_minute`. A disabled event is skipped: its queue is kept, `status` still reports `waiting`, and admission continues when it is turned on again. Each admitted user gets the Redis key `admitted:{event_id}:{user_id}` for 10 minutes.

Admission is atomic, so two instances never admit the same user twice. They do admit at twice the configured rate, so run one instance if the rate matters.

## Run

```bash
make up
WAITINGROOM_TOKEN_SECRET=local-dev-waitingroom-secret-change-me go run ./services/waitingroom/cmd
```
