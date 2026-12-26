# Gateway

nginx only. No custom proxy code. Files: `deploy/nginx/default.conf.template` (routes, headers, errors, timeouts), `deploy/nginx/16-gateway.envsh` (turns env vars into config lines), tests in `deploy/nginx/gateway_test.go` (real nginx in Docker, fake upstreams).

Later tickets add to the same file: JWT and `auth_request` (57 and after).

## Request flow

1. The client (or the load balancer) calls the gateway. nginx listens on 8080 inside the container (see Port).
2. nginx resolves the client IP. `X-Forwarded-For` is believed only when the TCP peer is inside `TRUSTED_PROXIES`. Otherwise the socket address is used.
3. nginx keeps the incoming `X-Request-Id` if it is 1 to 128 characters of `A-Za-z0-9._-`, otherwise it makes a new one.
4. nginx counts the request against the client IP's bucket. Over the limit is a 429 (see Rate limiting).
5. nginx picks a route by path (table below). No match is a 404 in the standard error shape. `/internal/**` is always a 404.
6. nginx forwards to one instance of the service (round robin), with `X-Real-IP`, `X-Forwarded-For` (both the resolved client IP, never a client-supplied chain) and `X-Request-Id`.
7. The response goes back with one `X-Request-Id` header. Errors made by nginx use `{"error":{"code":"...","message":"..."}}`. Responses from services, including their own 404s, pass through unchanged.

`GET /healthz` is answered by nginx itself (`{"status":"ok"}`) and never touches a service. The load balancer uses it.

## Route table

nginx checks regex locations in file order, first match wins. Keep specific routes above general ones.

| Path | Service | Env var |
|---|---|---|
| `/events/{id}/seats` | Booking | `BOOKING_ADDRS` |
| `/holds`, `/holds/**`, `/bookings`, `/bookings/**` | Booking | `BOOKING_ADDRS` |
| `/events`, `/events/**` | Event | `EVENT_ADDRS` |
| `/queue/**` | Waiting Room | `WAITINGROOM_ADDRS` |
| `/search` | Search | `SEARCH_ADDRS` |
| `/webhooks/stripe` | Payment | `PAYMENT_ADDRS` |
| `/healthz` | nginx | none |
| `/internal/**` and anything else | 404 | none |

## Port

nginx listens on 8080 in the container. The image runs as a non-root user, which cannot reliably bind ports below 1024, so the config never uses 80. To serve port 80, publish it outside the container and leave nginx alone: in compose `ports: ["80:8080"]`, and in production the load balancer listener forwards to the container's 8080.

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `*_ADDRS` | `127.0.0.1:9` | One or more `host:port`, comma or space separated. The default refuses connections, so a service that is not deployed yet answers 502 |
| `TRUSTED_PROXIES` | empty | CIDR ranges allowed to set the client IP (the load balancer subnets). Empty trusts nobody |
| `PROXY_CONNECT_TIMEOUT` | `2s` | |
| `PROXY_READ_TIMEOUT` | `10s` | Also the send timeout |
| `MAX_FAILS`, `FAIL_TIMEOUT` | `2`, `10s` | After `MAX_FAILS` failures an instance is skipped for `FAIL_TIMEOUT` |
| `RATE_LIMIT_RPS` | `10` | Requests per second allowed per client IP. Whole number |
| `RATE_LIMIT_BURST` | `20` | Extra requests allowed at once above the rate |
| `RATE_LIMIT_ZONE_SIZE` | `10m` | Memory for the per-IP counters |

Values are operator config and are put into the nginx config as is. Do not take them from user input.

## Rate limiting

`limit_req` with zone `perip`, one bucket per client IP.

- **Key:** the client IP resolved by `real_ip` (`$binary_remote_addr`), not the raw header. `X-Forwarded-For` counts only from `TRUSTED_PROXIES`, so a spoofed header from any other peer shares the socket IP's bucket.
- **Over the limit:** 429 `{"error":{"code":"rate_limited",...}}` with `Retry-After: 1`. The first `RATE_LIMIT_BURST` extra requests pass at once (`nodelay`), the rest are rejected until the bucket refills at `RATE_LIMIT_RPS`. The request never reaches a service.
- **Memory:** the zone has a fixed size (`RATE_LIMIT_ZONE_SIZE`). When it is full nginx evicts the least recently used entries, so memory cannot grow without bound.
- **Not limited:** `/healthz`, and every path nginx answers itself with `return` (unknown paths, `/internal/**`). nginx runs `return` before `limit_req`. Only proxied routes are counted.
- **Ceiling:** each nginx instance counts on its own. With N instances the effective limit is about N times the setting. The CDN WAF rule is the main per-IP defence, this is the backstop.

## Failures

- Over the rate limit: 429 (`rate_limited`), see Rate limiting.
- Instance refuses or resets: nginx tries the next instance, then answers 502 (`bad_gateway`).
- Instance times out: 504 (`gateway_timeout`).
- Passive health check: `max_fails` and `fail_timeout` take a bad instance out of rotation. nginx ignores them for a service with a single address.
- Retries: GET and other idempotent requests go to the next instance after an error or timeout. A POST is never retried once it was sent, so a hung booking is not created twice. If the connection cannot be opened at all nothing was sent, so nginx may try the next instance for a POST too.

## How to add a route

1. If the service is new, add `<NAME>_ADDRS` handling to `16-gateway.envsh` (one `export <NAME>_SERVERS=...` line) and an `upstream <name> { ${<NAME>_SERVERS} }` line to the template.
2. Add a `location` line to the template. Put it above any broader route it overlaps, and anchor regexes with `(/|$)`.
3. Add a row to `routed` (and near misses to `notFound`) in `TestRoutes`, and a row to the table above.
4. Run `go test ./deploy/nginx/`.

## Image and compose

`deploy/docker/gateway.Dockerfile` builds on `nginxinc/nginx-unprivileged` (non-root, uid 101). It copies the template to `/etc/nginx/templates/` and the script to `/docker-entrypoint.d/`. The image entrypoint renders the config from environment variables at start. Build it with `make image-gateway`.

The compose service `gateway` publishes `127.0.0.1:8080:8080`. `docker compose up` does not rebuild an existing image, so after editing the Dockerfile or the nginx files run `docker compose up -d --build gateway`.

Health: the compose healthcheck calls `GET /healthz`, which nginx answers itself. Healthy means nginx is up with a valid config. It says nothing about the services behind it, so one dead service only turns its own routes into 502. Check a service directly on its published port (Event `8081`, Waiting Room `8086`).

To add a service to compose, add its `*_ADDRS` line to the `gateway` environment (`<service>:<port>`) and a `depends_on` entry with `condition: service_started`.

## Known limits

- A name that resolves to several addresses (A and AAAA, or several A records) becomes several instances inside nginx. nginx resolves names once, when it starts or reloads.
- nginx refuses to start when an upstream host name does not resolve. In compose, only services that have a compose entry get a `*_ADDRS` value. The others keep the default `127.0.0.1:9` and answer 502. Never point `*_ADDRS` at a service name that compose does not define.
- Because names are resolved once, recreating a service (new container IP) leaves the gateway talking to the old address. Run `docker compose restart gateway` after it.
- `X-User-*` headers from the client are not stripped yet. Ticket 57 does that together with authentication.
