# Ticket Booking System: Architecture

Built incrementally. Add a component only when a load test or failure shows the need.

## Current: Step 8 (adds CDN and load balancer)

Six services plus Keycloak (open source identity provider), AWS SNS + SQS for async events, one Postgres database (schema per service), Elasticsearch for search, Redis for holds and waiting room, Stripe for payment. Traffic enters through a CDN and a load balancer in front of multiple gateway instances.

Visual version: `architecture.excalidraw`.

```mermaid
flowchart LR
    C[Client<br/>browser / mobile] -- HTTPS --> CDN[CDN + WAF<br/>CloudFront]
    CDN -- "static: /assets/**" --> S3[(S3<br/>static site)]
    CDN -- "dynamic: /api/**, /auth/**" --> ALB[Load Balancer<br/>ALB, multi-AZ]
    ALB -- "/api/**" --> GW[Gateway<br/>nginx x2+, path routing,<br/>rate limits]
    ALB -- "/auth/** (login: OIDC + PKCE)" --> KC[Keycloak<br/>identity provider]
    GW -. "auth_request" .-> AZ[authz sidecar<br/>JWT, role, queue token]
    AZ -. "JWKS (cached)" .-> KC
    AZ -. "queue on? (cached 10 s)" .-> WR
    C -. "card details<br/>(Stripe.js, never touch our servers)" .-> ST

    GW -- "/queue/**" --> WR[Waiting Room Service]
    GW -- "/events/**" --> ES[Event Service]
    GW -- "/search" --> SS[Search Service]
    GW -- "/holds, /bookings,<br/>/events/id/seats" --> BS[Booking Service]
    GW -- "/webhooks/stripe" --> PS[Payment Service]
    NS[Notification Service]

    subgraph PG[One Postgres database, five schemas]
        EDB[(schema: event)]
        BDB[(schema: booking)]
        PDB[(schema: payment)]
        NDB[(schema: notification)]
        KDB[(schema: keycloak)]
    end

    ES --> EDB
    SS --> EL[(Elasticsearch<br/>index: events)]
    BS --> BDB
    PS --> PDB
    NS --> NDB
    KC --> KDB
    BS --> R[(Redis<br/>seat holds, TTL)]
    WR --> RQ[(Redis<br/>waiting room queue + tokens)]

    BS -. "sync: POST /internal/payments" .-> PS

    K[[AWS SNS topics + SQS queues<br/>event bus]]
    ES -- "event.created / updated" --> K
    K -- "event.*" --> SS
    K -- "event.*" --> BS
    PS -- "payment.succeeded / failed" --> K
    K -- "payment.*" --> BS
    BS -- "booking.confirmed / cancelled / rejected" --> K
    K -- "booking.confirmed / cancelled" --> NS
    KC -- "user.registered / updated<br/>(event listener plugin)" --> K
    K -- "user.*" --> NS
    K -- "booking.rejected" --> PS

    NS --> EP[Email / SMS provider<br/>SES, Twilio, external]
    PS <--> ST[Stripe<br/>external]
```

Each producer writes the event to an outbox table in its own transaction. A relay publishes outbox rows to SNS. See "Messaging: SNS, SQS, outbox".

Gateway rule: `/holds` and `/bookings` for a waiting-room-enabled event require a valid queue token. No token: 403.

The gateway is nginx (routing, rate limits) plus a small Go service, `authz`, that nginx asks about every protected request. Each gateway instance runs both. See "Gateway: nginx and authz" and "Edge: CDN and load balancer".

### Service ownership

| | Event | Search | Booking | Payment | Notification |
|---|---|---|---|---|---|
| Role | Source of truth for catalog | Query-optimized copy of events | Inventory, holds, bookings | Stripe wrapper, payment records | Email / SMS delivery |
| Load | Low-medium reads, rare writes | Read-heavy | Write-heavy, bursty | Low, spiky | Bursty after confirms |
| Consistency | Strong for writes | Eventual | Strong required | Strong required | At-least-once, deduped |
| Owns | `events`, `venues`, seat layout | Elasticsearch index `events` | `seat_inventory`, `bookings`, Redis holds | `payments`, `stripe_events` | `notifications`, templates |
| Scales by | Cache, replicas | Add ES nodes, shards, replicas | Sharding by `event_id` | Stripe does the heavy work | More consumers in group |

Rules:

- One Postgres database, one schema per service (`event`, `booking`, `payment`, `notification`, plus `keycloak` owned by Keycloak). Search uses Elasticsearch, not Postgres.
- One DB role per service. Role has access to its own schema only.
- No cross-schema joins. No cross-schema foreign keys.
- Shared database is physical convenience only. Ownership stays strict.
- Split a schema into its own database later: change connection string, no code change.
- Services store other services' data as plain IDs or denormalized copies.
- Sync HTTP only when the caller needs the answer now (Booking asks Payment for a `client_secret`). Everything else: events on SNS + SQS.
- Search index is derived. It can be rebuilt from Event Service at any time.
- Only Payment Service talks to Stripe. Stripe keys live there only.
- Only Notification Service talks to the email/SMS provider.
- Only Keycloak stores credentials and sessions. Services never see passwords.

### Messaging: SNS, SQS, outbox

Replaces the sync service-to-service calls that could fail halfway.

Pattern: SNS topic per event type, one SQS queue per consumer, queue subscribed to the topics it needs (fan-out). Each queue has its own DLQ. SNS alone has no retry buffer, so every consumer gets a queue.

Event type (`event.created`) is the logical name. SNS topic names use hyphens (`event-created`).

| SNS topic | Producer | Subscribed queue (consumer) | Queue type |
|---|---|---|---|
| `event-created`, `event-updated` | Event | `booking-inventory-q` (Booking creates inventory) | Standard |
| `event-created`, `event-updated` | Event | `search-index-q` (Search indexes document) | Standard |
| `payment-succeeded`, `payment-failed` | Payment | `booking-payments-q` (Booking confirms or cancels) | FIFO |
| `booking-rejected` | Booking | `payment-refunds-q` (Payment refunds) | FIFO |
| `booking-confirmed`, `booking-cancelled`, `payment-failed` | Booking, Payment | `notification-q` (Notification sends) | FIFO |
| `user-registered`, `user-updated` | Keycloak (event listener plugin) | `notification-q` (Notification upserts contact info) | FIFO, group = `user_id` |

Each queue has `<name>-dlq`: `maxReceiveCount = 5`, retention 14 days.

Queue settings:

- FIFO queues: `MessageGroupId = booking_id`. Messages for one booking stay in order. `MessageDeduplicationId = message_id`.
- Standard queues for event topics: updates are idempotent upserts, order does not matter.
- Long polling: `WaitTimeSeconds = 20`, batch up to 10.
- Visibility timeout 60 s, longer than worst-case processing time. Delete the message only after success.
- SNS to SQS subscription uses raw message delivery. Consumer sees the envelope directly.

Envelope: `message_id` (UUID), `type`, `occurred_at`, `payload`. Keep under 256 KB (SQS limit). Payload carries denormalized data the consumer needs, for example `user_id`, event name, seat labels. Contact info is not in booking events. Consumers never call back to ask.

Outbox pattern (producer side):

- Table `outbox(id, topic, key, payload, created_at, published_at)` in the producer's own schema.
- State change and outbox row are written in the same local transaction. Both commit or neither.
- Relay process polls: `SELECT ... WHERE published_at IS NULL ORDER BY created_at LIMIT 100 FOR UPDATE SKIP LOCKED`. Calls `sns:PublishBatch` (10 per call). Marks `published_at`.
- Publish succeeds, mark fails: row sent again. Delivery is at-least-once.
- Partial index on `outbox(created_at) WHERE published_at IS NULL` keeps the poll cheap.

Idempotent consumers:

- Duplicates will arrive. Consumer handles each `message_id` once.
- Table `processed_messages(message_id PK)` in consumer schema. Insert in the same transaction as the effect.
- Or natural idempotency: `INSERT ... ON CONFLICT DO NOTHING`, Elasticsearch upsert by `_id`, `UPDATE ... WHERE status='pending'`.
- FIFO dedupe window is only 5 minutes. It does not replace idempotent consumers.
- Failure: consumer does not delete the message. It reappears after the visibility timeout. After 5 receives it moves to the DLQ. A bad message never blocks the queue.

DLQ operations:

- CloudWatch alarm: `ApproximateNumberOfMessagesVisible > 0` on every DLQ.
- Replay: SQS "redrive to source queue" (console or `StartMessageMoveTask` API). Fix the bug first, then redrive. Safe because consumers are idempotent.

```mermaid
sequenceDiagram
    participant S as Producer Service
    participant D as Producer schema
    participant RL as Outbox relay
    participant T as SNS topic
    participant Q as SQS queue (+ DLQ)
    participant C as Consumer

    S->>D: tx: business change + INSERT outbox row
    D-->>S: commit
    loop poll
        RL->>D: SELECT unpublished (SKIP LOCKED)
        RL->>T: PublishBatch (group = booking_id)
        T-->>RL: ack
        RL->>D: set published_at
    end
    T->>Q: fan-out to each subscribed queue
    Q->>C: ReceiveMessage (long poll)
    C->>C: tx: INSERT processed_messages + apply effect
    C->>Q: DeleteMessage
    Note over Q: not deleted: visible again after timeout, DLQ after 5 receives
```

Why SNS + SQS over Kafka here:

- Fully managed. No brokers to run or replicate.
- Built-in DLQ and redrive.
- Pay per request. Cheap at low volume.
- Cost: no replay of consumed messages, 14 day retention, ordering only per FIFO group (about 300 msg/s per API action, 3000 with batching), AWS lock-in.
- Switch to Kafka if replay, event sourcing, or stream analytics become requirements.

### Notification Service

Sends messages after something happens. No booking logic. No public endpoints.

| Trigger (consumes) | Message |
|---|---|
| `booking.confirmed` | Ticket email: QR code, PDF, seat, event, time |
| `booking.cancelled` | Booking cancelled, refund note |
| `payment.failed` | Payment failed, retry link |
| Later: reminders, event changes | Scheduled and broadcast messages |

Flow:

```mermaid
sequenceDiagram
    participant K as SNS + SQS
    participant N as Notification Service
    participant D as schema notification
    participant P as Email provider (SES)

    K->>N: booking.confirmed (payload has user_id, seat, event)
    N->>D: SELECT contact by user_id (local copy)
    N->>D: INSERT notification (dedupe_key = booking_id + type), status=queued
    alt unique violation
        N-->>K: delete message (already handled)
    else new
        N->>P: send email
        alt provider ok
            N->>D: status=sent
        else provider error or timeout
            N->>D: attempts+1, retry with backoff
            Note over N: after 5 receives SQS moves the message to the DLQ
        end
        N-->>K: delete message
    end
```

Data (schema `notification`):

```mermaid
erDiagram
    NOTIFICATION {
        bigint id PK
        bigint user_id
        string type "booking_confirmed / payment_failed / ..."
        string channel "email / sms"
        string to_address "from user_contact"
        string dedupe_key "UNIQUE: booking_id + type"
        string status "queued / sent / failed"
        int attempts
        string last_error
        timestamp created_at
        timestamp sent_at
    }
    USER_CONTACT {
        string user_id PK "Keycloak sub"
        string email
        string phone
        string channel_prefs "email / sms / none"
        timestamp updated_at
    }
```

Rules:

- Booking confirm never waits for email. Provider down means delayed email, not failed booking.
- Contact info comes from `user_contact`, a local copy fed by Keycloak `user-registered` and `user-updated` events. No runtime call to Keycloak.
- Missing contact row (event not yet processed): retry later, then DLQ.
- Sending is retried. Dedupe key stops duplicate emails.
- Provider API key lives in this service only.

### Waiting Room Service

Shapes traffic for hot events. Backend load is capped by admission rate, not by crowd size. Enabled per event (`queue_enabled` flag), off for normal events. Not the same thing as SQS: this queue holds users, SQS holds messages.

| Item | Design |
|---|---|
| Queue | Redis sorted set `queue:{event_id}`. Score = arrival timestamp. Member = `user_id`. |
| Join | `ZADD NX`. One slot per user. CAPTCHA at entry. |
| Position | `ZRANK`. |
| Admission | Worker every second: `ZPOPMIN N`. N from configured rate, for example 500 per minute. |
| Token | JWT: `event_id`, `user_id`, exp 10 min. Signed by Waiting Room Service. Authz (gateway) verifies signature. |
| Admitted state | Key `admitted:{event_id}:{user_id}` with TTL 10 min. |
| Client | Polls `GET /queue/{event_id}/status`. SSE or WebSocket later. |

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gateway
    participant Z as Authz (gateway sidecar)
    participant Q as Waiting Room Service
    participant R as Redis (waiting room)
    participant B as Booking Service

    C->>G: POST /queue/{event}/join (CAPTCHA)
    G->>Q: join
    Q->>R: ZADD queue:{event} NX ts user
    Q-->>C: position 48213

    loop every few seconds
        C->>Q: GET /queue/{event}/status
        Q->>R: ZRANK
        Q-->>C: position / wait estimate
    end

    Note over Q,R: Worker each second: ZPOPMIN N, set admitted key (TTL 10 min)

    C->>Q: GET /queue/{event}/status
    Q-->>C: admitted + JWT token

    C->>G: POST /holds (Authorization: queue token)
    G->>Z: auth_request (JWT, queue token, X-Event-Id)
    alt token invalid or missing
        Z-->>G: 403
        G-->>C: 403
    else valid
        G->>B: forward
    end
```

Rules:

- Token covers browse, hold, checkout. Expires in 10 minutes.
- Waiting Room Service never touches Booking data. Booking never reads the queue.
- Same Redis instance as holds is fine early. Different key prefixes. Separate instance later, so a queue storm cannot starve holds.
- Rate limiting rejects excess traffic. Waiting room keeps order and shapes it.

### Edge: CDN and load balancer

Request path: Client, CDN (CloudFront + WAF), load balancer (ALB), gateway (nginx + authz, 2+ instances), service.

CDN:

- Serves the static site from S3: JS, CSS, images, the waiting room page. Hashed file names, cache for 1 year.
- Caches public API reads. Absorbs most traffic on a hot sale, because everyone refreshes the event page.
- WAF at the edge: per-IP rate limit, bot control, geo rules. Bad traffic stops here and never reaches the origin.
- Terminates TLS (HTTP/2, HTTP/3).
- `stale-if-error`: if the origin is down, event pages still load from cache.

| Path | Cached | TTL | Notes |
|---|---|---|---|
| `/assets/**` (S3) | Yes | 1 year | Hashed names, immutable |
| `GET /events/{id}` | Yes | `s-maxage=60`, `stale-while-revalidate=300`, `stale-if-error=3600` | Invalidate on event update, TTL is the fallback |
| `GET /search` | Yes | `s-maxage=30` | Cache key = full query string |
| `GET /events/{id}/seats` | No | n/a | Live availability. Always origin |
| `/queue/**`, `/holds`, `/bookings`, `/auth/**`, `/webhooks/stripe` | No | n/a | Personal, live, or write traffic |

Cache rules:

- Services set `Cache-Control` on responses. The CDN obeys it. The service decides what is cacheable.
- Cacheable routes are public. The CDN strips `Authorization` and cookies from them so the cache key stays small.
- Event Service calls CloudFront `CreateInvalidation` for `/events/{id}` after an update. Failure is tolerated: the 60 s TTL corrects it.

Load balancer (ALB, layer 7):

- Spreads requests across gateway instances in 2+ availability zones. Gateways are stateless (JWT, no sticky sessions).
- Path routing: `/auth/**` goes to the Keycloak target group. Everything else goes to the gateway target group.
- Keycloak is separate from the gateway: login traffic must not need a JWT.
- Health checks: `/healthz` on gateways, `/health/ready` on Keycloak. Unhealthy instances leave rotation. Connection draining on deploy.
- Terminates TLS toward the CDN (ACM certificate). Algorithm: least outstanding requests.
- Each service scales on its own (ECS service auto scaling): the gateway on request count and CPU, other HTTP services on CPU, queue consumers also on queue depth.

Origin protection and client IP:

- ALB accepts only the CDN: CloudFront adds a secret header (`X-Origin-Verify`) that an ALB rule requires, or use the CloudFront prefix list in the security group. Direct hits get 403.
- Client IP comes from `X-Forwarded-For`. nginx trusts it only from the ALB subnets (`set_real_ip_from`). The per-IP limit at the gateway uses that IP.

Behind the gateway:

- Each service runs 2+ instances. The gateway balances to them with nginx `upstream` and health checks. Alternatives: an internal ALB per service, or a Kubernetes Service.
- Services are stateless: state lives in Postgres, Redis, Elasticsearch, SQS.

Hot-sale effect: the CDN absorbs static and event-page traffic. The waiting room page is static. Only `/queue/**` polling, holds, and bookings reach the origin.

```mermaid
sequenceDiagram
    participant C as Client
    participant D as CDN + WAF
    participant S as S3
    participant L as ALB
    participant G as Gateway
    participant E as Event Service

    C->>D: GET /assets/app.js
    D->>S: miss only
    S-->>D: file (cached 1 year)
    D-->>C: file

    C->>D: GET /api/events/42
    alt cache hit
        D-->>C: cached JSON (age under 60 s)
    else miss
        D->>L: forward
        L->>G: pick healthy instance
        G->>E: route
        E-->>G: JSON + Cache-Control: s-maxage=60
        G-->>L: response
        L-->>D: response
        D-->>C: JSON (stored for next users)
    end

    C->>D: POST /api/holds (Bearer JWT)
    D->>L: never cached, WAF checks first
    L->>G: forward
```

### Authentication (Keycloak)

Keycloak is the identity provider. It owns credentials, sessions, MFA, social login, email verification, and roles. Services never see passwords.

Setup:

- Realm `ticketing`. Client `web` (public client, PKCE). Roles: `user`, `admin`.
- Runs as its own container with its own schema `keycloak` in Postgres. Only Keycloak touches that schema.
- Brute-force detection on. Rate-limit `/auth/**` with a WAF rate rule: it goes from the ALB to Keycloak and never passes the gateway.

Tokens:

- Login: OIDC authorization code flow with PKCE.
- Access token: JWT, 10 minutes. Claims: `sub` (user id), `roles`, `iss`, `aud`, `exp`.
- Refresh token: 30 days, rotating.
- Waiting room token is separate. It proves "admitted to queue", not identity. It embeds the `sub` from the access token.

```mermaid
sequenceDiagram
    participant C as Client
    participant K as Keycloak
    participant G as Gateway (nginx)
    participant Z as Authz (sidecar)
    participant B as Booking Service

    C->>K: login (authorization code + PKCE)
    K-->>C: access JWT (10 min) + refresh token
    C->>G: POST /holds (Bearer JWT + queue token)
    G->>G: strip every incoming X-User-* header
    G->>Z: auth_request (headers only)
    Z->>Z: verify signature (cached JWKS), exp, iss, aud
    alt invalid or expired
        Z-->>G: 401
        G-->>C: 401
    else valid
        Z-->>G: 200 + X-User-Id = sub, X-User-Roles
        G->>B: forward with X-User-Id, X-User-Roles
        B->>B: trust X-User-Id, use as user_id
    end
    Note over C,K: token expired: client uses refresh token against Keycloak
```

Gateway rules:

| Route | Rule |
|---|---|
| `GET /events/{id}`, `GET /search` | Public |
| `GET /events/{id}/seats` | Public |
| `POST /queue/{event}/join`, `GET /queue/{event}/status` | JWT required (one slot per user) |
| `POST /holds`, `DELETE /holds/{seat}`, `POST /bookings`, `GET /bookings/{id}` | JWT required, plus queue token if the event uses the waiting room |
| `POST /events`, `PUT /events/{id}` | JWT with role `admin` |
| `POST /webhooks/stripe` | No JWT. Stripe signature verified by Payment Service |
| `/internal/**` | Not exposed through gateway |

Rules:

- Authz validates the JWT locally with cached JWKS. It never calls Keycloak per request.
- Services are reachable only from the gateway (private subnet, security groups). They trust `X-User-Id`.
- Ownership check in Booking: `GET /bookings/{id}` only if `booking.user_id = X-User-Id`. No user_id from the request body.
- Keycloak event listener plugin publishes `user-registered` and `user-updated` to SNS. Notification keeps the contact copy.
- Keycloak down: login fails. Users with valid tokens keep booking until expiry.
- Revocation is delayed up to the access token lifetime (10 min). Acceptable for ticketing.

### Gateway: nginx and authz

nginx proxies. A small Go service, `authz`, decides. Each gateway instance runs both (authz as a sidecar on `localhost`). nginx asks authz with `auth_request` before it forwards a protected request.

| nginx | authz |
|---|---|
| Routes by path, balances to 2+ instances per service, health checks, timeouts | Validates the JWT (cached JWKS), checks role `admin`, checks the queue token |
| Marks each route public or protected. Unmarked means protected | Asks the Waiting Room whether the queue is on (cached 10 s) |
| Strips incoming `X-User-*`, sets `X-User-Id` and `X-User-Roles` from the authz answer | Answers 200 with user headers, 401, or 403 |
| Per-IP and per-user rate limits, JSON error pages | No proxying. Holds only caches |

Constraints that shape the design:

- `auth_request` sees headers, not the body. `POST /holds` and `POST /bookings` carry the event in the body, so the client also sends `X-Event-Id`. Authz checks the queue token against that header. Booking rejects a request whose body `event_id` differs from it, so a token for event A cannot book event B.
- nginx relays only 401 and 403 from authz. Any other status becomes a 500, so authz answers only 200, 401, or 403.
- Authz down: nginx returns 503 and forwards nothing (fail closed).
- nginx applies `limit_req` before `auth_request`, so the user id is not known yet. Per-user limits run in a second internal nginx server block (loopback only) that the request reaches after auth, and key on `X-User-Id`.
- Waiting Room down: fail closed for events last known to be enabled, fail open for the rest.

Why not one custom Go gateway: the proxy part (timeouts, retries, health, HTTP details) is well tested in nginx, and the only custom code is the decision logic. Envoy or Traefik with `ext_authz` or forward-auth would use the same split.

### Endpoints

| Service | Method | Path | Purpose |
|---|---|---|---|
| Event | GET | `/events/{id}` | Event detail |
| Event | POST | `/events` | Create (admin) |
| Event | PUT | `/events/{id}` | Update (admin) |
| Waiting room | POST | `/queue/{event_id}/join` | Join waiting room (CAPTCHA) |
| Waiting room | GET | `/queue/{event_id}/status` | Position, or token when admitted |
| Search | GET | `/search?q=&city=&from=&to=` | Search events |
| Booking | GET | `/events/{id}/seats` | Live seat status |
| Booking | POST | `/holds` | Hold seat, TTL |
| Booking | DELETE | `/holds/{seat_id}` | Release hold |
| Booking | POST | `/bookings` | Start checkout: pending booking + PaymentIntent (idempotency key). Returns `client_secret` |
| Booking | GET | `/bookings/{id}` | Booking status (client polls) |
| Payment | POST | `/internal/payments` | Create Stripe PaymentIntent (called by Booking) |
| Payment | POST | `/webhooks/stripe` | Stripe events. Signature verified |

Removed in this step: `/internal/index`, `/internal/inventory`, `/internal/bookings/{id}/confirm|cancel`. SNS + SQS events replace them. Notification has no HTTP endpoints. The only sync internal call left is Booking to Payment.

### Data

Schema `event`:

```mermaid
erDiagram
    VENUE ||--o{ EVENT : hosts
    EVENT ||--o{ SEAT_LAYOUT : has

    EVENT {
        bigint id PK
        string name
        bigint venue_id FK
        timestamp starts_at
    }
    SEAT_LAYOUT {
        bigint id PK
        bigint event_id FK
        string label
        int price
    }
```

Elasticsearch index `events` (denormalized, one document per event, `event_id` is the document `_id`):

| Field | Type | Use |
|---|---|---|
| `name` | `text` + `edge_ngram` subfield | Full-text match, autocomplete |
| `venue_name` | `text` | Full-text match |
| `city` | `keyword` | Filter, facet |
| `category` | `keyword` | Filter, facet |
| `starts_at` | `date` | Range filter, sort |
| `min_price` | `integer` | Range filter, sort |

Query: `multi_match` on `name^3`, `venue_name` with `fuzziness: AUTO`, plus `filter` on city, category, date range, price. Sort by relevance, then `starts_at`.

Schema `booking`:

```mermaid
erDiagram
    SEAT_INVENTORY ||--o{ BOOKING : "booked by"

    SEAT_INVENTORY {
        bigint seat_id PK
        bigint event_id "plain ID, no FK"
        int price "copied at creation"
        string status "available / booked"
    }
    BOOKING {
        bigint id PK
        bigint seat_id FK
        bigint event_id
        bigint user_id
        string status "pending / confirmed / cancelled"
        string idempotency_key "UNIQUE"
        timestamp created_at
    }
```

Partial unique index: `UNIQUE (seat_id) WHERE status IN ('pending','confirmed')`. Cancelled rows free the seat. Only one live booking per seat.

Each producer schema (`event`, `booking`, `payment`) also has an `outbox` table. Each consumer schema (`booking`, `payment`, `notification`) also has `processed_messages`.

Schema `payment`:

```mermaid
erDiagram
    PAYMENT {
        bigint id PK
        bigint booking_id "plain ID, no FK"
        bigint user_id
        int amount
        string currency
        string status "created / succeeded / failed / refunded"
        string stripe_payment_intent_id "UNIQUE"
        string idempotency_key "UNIQUE"
        timestamp created_at
    }
    STRIPE_EVENT {
        string stripe_event_id PK "dedupe webhooks"
        timestamp processed_at
    }
```

### Event creation flow

```mermaid
sequenceDiagram
    participant A as Admin
    participant E as Event Service
    participant K as SNS + SQS
    participant B as Booking Service
    participant S as Search Service

    A->>E: POST /events
    E->>E: tx: insert event + seat layout + outbox(event.created)
    E-->>A: 201
    E->>K: relay publishes event.created
    par Booking consumes
        K->>B: event.created
        B->>B: tx: insert seat_inventory (ON CONFLICT DO NOTHING)
    and Search consumes
        K->>S: event.created
        S->>S: upsert Elasticsearch document by event_id
    end
```

Failure cases:

- Booking or Search down: the SQS queue holds the event (up to 14 days). Consumer catches up on restart. No lost inventory, no stale index.
- Admin gets 201 before inventory exists (milliseconds). Booking returns 404 for that event until the consumer runs. Acceptable.
- Poison event: retried, then DLQ. Alert on DLQ depth.
- Search and Booking have separate SQS queues. One failing does not block the other.

### Search flow

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Search Service
    participant E as Elasticsearch

    C->>S: GET /search?q=coldpay&city=dhaka
    S->>E: multi_match (fuzzy) + filters
    E-->>S: ranked hits
    S-->>C: results (event_id, name, date, min_price)
    Note over C: Client opens event, calls Booking for live seats
```

Why Elasticsearch over Postgres full-text:

- Relevance ranking, typo tolerance (`coldpay` finds Coldplay), autocomplete, facets.
- Search load leaves the booking database. A heavy search cannot slow bookings. Postgres full-text would share the same instance.
- Scales out by adding nodes and shards.
- Cost: one more system to run, and the index is eventually consistent (about 1 second refresh).

Rules:

- Event Service is the source of truth. The index is derived.
- Elasticsearch down: search fails, booking keeps working. Event pages still load by `event_id`.
- Results show no seat availability. Booking Service gives live status.
- Reindex job: build `events_v2` from Event Service, then swap the `events` alias to it. Zero downtime. Fixes drift and mapping changes.

### Seat hold (Redis)

Hold lives in Redis, not Postgres. Postgres stores only confirmed state.

Key: `hold:{event_id}:{seat_id}`. Value: `user_id`. TTL: 600 seconds. Extended to 900 seconds at checkout.

```mermaid
stateDiagram-v2
    [*] --> Available
    Available --> Held: SET NX EX 600 (Redis)
    Held --> Available: TTL expiry / user releases / payment failed
    Held --> Pending: checkout starts, TTL extended
    Pending --> Available: payment failed / timeout
    Pending --> Booked: payment succeeded
    Booked --> [*]
```

Held and Pending are Redis plus booking row states. `seat_inventory` shows only `available` or `booked`.

### Hold flow

```mermaid
sequenceDiagram
    participant C as Client
    participant B as Booking Service
    participant R as Redis
    participant D as schema booking

    C->>B: POST /holds (seat_id)
    B->>D: seat booked?
    alt already booked
        B-->>C: 409 seat taken
    end
    B->>R: SET hold:{event}:{seat} user NX EX 600
    alt nil (someone holds)
        B-->>C: 409 seat taken
    else OK
        B-->>C: 200 held, expires_at
    end
```

Redis commands:

- Hold: `SET hold:{event}:{seat} {user} NX EX 600`.
- Release: Lua script. Delete only if value equals caller.
- Extend: Lua script. `EXPIRE` only if value equals caller.
- Seat map: Postgres booked seats + Redis `MGET` of hold keys for the event, in one pipeline.

### Payment flow (saga)

Card data goes browser to Stripe directly (Stripe.js). Our servers never see it. Final result arrives by webhook, not by client report. Downstream steps run through SNS + SQS.

```mermaid
sequenceDiagram
    participant C as Client
    participant B as Booking Service
    participant R as Redis
    participant P as Payment Service
    participant S as Stripe
    participant K as SNS + SQS
    participant D as schema booking

    C->>B: POST /bookings (seat_id, idempotency key)
    B->>R: verify hold owner, extend TTL to 900s (Lua)
    alt hold missing or not owner
        B-->>C: 409 hold expired
    end
    B->>D: INSERT booking status=pending (partial unique on seat_id)
    B->>P: POST /internal/payments (booking_id, amount, idempotency key)
    P->>S: create PaymentIntent (Idempotency-Key header)
    S-->>P: payment_intent_id, client_secret
    P->>P: INSERT payment status=created
    P-->>B: client_secret
    B-->>C: 201 pending, client_secret

    C->>S: confirm payment (Stripe.js, card details)

    S->>P: webhook payment_intent.succeeded
    P->>P: verify signature, dedupe stripe_event_id
    P->>P: tx: payment=succeeded + outbox(payment.succeeded)
    P-->>S: 200 (fast, before any downstream work)

    P--)K: payment.succeeded (outbox relay publishes to SNS)
    K--)B: payment.succeeded (from booking-payments-q)
    B->>D: tx: booking=confirmed WHERE pending, seat_inventory=booked, outbox(booking.confirmed)
    B->>R: DEL hold (Lua, owner check)
    B--)K: booking.confirmed (Notification sends email)

    C->>B: GET /bookings/{id} (poll)
    B-->>C: confirmed, ticket
```

Failure branches:

```mermaid
flowchart TD
    A[Booking pending] --> B{Outcome}
    B -- "payment_intent.payment_failed" --> F[Payment publishes payment.failed]
    F --> G[Booking consumes: cancel, DEL hold, publish booking.cancelled]
    B -- "no webhook, timeout 15 min" --> H[Reconciliation job]
    H --> I[Ask Stripe for intent status]
    I -- not succeeded --> J[Cancel intent, cancel booking, DEL hold]
    I -- succeeded --> K[Confirm booking]
    B -- "payment.succeeded arrives, booking already cancelled" --> M[Booking publishes booking.rejected]
    M --> L[Payment consumes: refund via Stripe, status=refunded]
```

### Correctness rules

- Seat update and booking confirm: one local transaction in schema `booking`.
- Hold via Redis `SET NX EX`. Atomic, one round trip, no read-then-write.
- Release and extend via Lua. Compare owner, then act, atomically.
- Redis is not source of truth. Postgres partial unique index on `seat_id` is.
- `UNIQUE(idempotency_key)` on `bookings` and `payments`. Retries do not duplicate.
- Stripe `Idempotency-Key` header on every create call. Retry creates one PaymentIntent.
- Webhook: verify signature, dedupe by `stripe_event_id`. Stripe retries delivery. Handler must be idempotent.
- Webhook handler returns 200 right after the local transaction. Downstream work happens via SNS + SQS.
- Booking becomes `confirmed` only after webhook. Never trust the client's "payment done" message.
- Late success after cancel or expiry: refund automatically.
- Booking never calls Event Service at runtime. Price is copied into inventory.
- Every event is written to an outbox in the same transaction as the state change. No dual write.
- Every consumer is idempotent (`processed_messages` or natural idempotency). SQS delivers at-least-once.

### Not included yet

Database replicas, sharding, user profile service, analytics consumer, multi-region.

## Known limits of Step 8 (next steps come from these)

1. Single instance per service: crash means downtime.
2. Redis is a single instance. Crash loses holds. Needs replica or persistence.
3. One shared database: one service's heavy query can slow the others. Single point of failure.
4. Booking to Payment (`POST /internal/payments`) is still sync. Payment down means checkout fails. Add timeout, retry, circuit breaker.
5. SQS messages max 256 KB, retention max 14 days, no replay of consumed messages. Keep payloads small. Use an S3 pointer for large data.
6. Search index reindex job (alias swap) is designed, not built.
7. CDN invalidation is best effort. Event pages can be stale up to 60 s. Never cache anything with seat availability or user data.
8. No user profile service. Contact info is a copy in Notification, fed by Keycloak events. Add a User Service if profile logic grows (addresses, order history).
9. Reconciliation job is not built yet.
10. Waiting room Redis is a single instance. Crash loses queue order. Needs persistence or replica.
11. Waiting room admits by rate, not by live backend capacity. Adaptive admission later.
12. Elasticsearch is a single node. Needs 3 nodes for production. Not needed at current load.
13. Outbox relay polls. Adds latency (about 100 ms to 1 s). Shorten the interval, keep the partial index. Log-based CDC (Debezium) targets Kafka, not SNS.
14. DLQ redrive is built in, but CloudWatch alarms on DLQ depth must be set up.
15. Notification stores `channel_prefs` but has no unsubscribe link or preferences UI yet.
16. Keycloak is a single instance. Run 2 or more behind the ALB with a shared DB for production.
17. Keycloak event listener publishes to SNS without an outbox. A missed event leaves `user_contact` stale. Needs a periodic sync from the Keycloak admin API.
18. Access token revocation delay up to 10 minutes.
19. ALB scales automatically, but a sudden 100x spike can outrun it. Ask AWS to pre-warm before a known sale, or rely on the waiting room and CDN to flatten the spike.
20. Internal load balancing (gateway to services) is nginx upstream, with no service discovery yet.
21. Single region. A region outage means downtime.
22. Gateway rate limits are per nginx instance (`limit_req` keeps state in memory). With N instances the effective limit is about N times the setting. The WAF rule is the main per-IP defence. Move per-user counters to Redis if needed.
23. Authz is on the path of every protected request. It runs as a sidecar so it scales and fails with its gateway instance. If it is down, protected routes return 503.

## Open decisions

- Language / stack.
- Code or design only.
- Reserved seats or general admission (diagram assumes reserved).
