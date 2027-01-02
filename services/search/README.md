# Search service

Owns the OpenSearch index of events. It creates the index on start, keeps it up to date from the `search-index-q` queue, and serves `GET /search` and `GET /healthz`.

## Container

`make image-search` builds the image. `make up` starts it on `127.0.0.1:8084` after OpenSearch and Floci are healthy, and the gateway routes `/search` to it. Run `make tf-local-apply` first, because the service exits without `SQS_SEARCH_INDEX_Q_URL`. `make up` does not rebuild an existing image, so run `make image-search` after changing the code. Stop any local `go run` of this service first, because it uses the same port.

## Run

From the repository root:

```sh
docker compose up -d --wait
make tf-local-apply
set -a; . ./.env; . deploy/terraform/envs/local/messaging.env; set +a
AWS_ENDPOINT_URL=http://localhost:4566 go run ./services/search/cmd
```

```sh
curl localhost:8084/healthz
```

The service exits if the queue URL is missing or it cannot set up the index.

## Configuration

| Variable | Default |
|---|---|
| `SEARCH_OPENSEARCH_URL` | `http://localhost:9200` |
| `SEARCH_ADDR` | `:8084` |
| `SQS_SEARCH_INDEX_Q_URL` | required, written to `messaging.env` by `make tf-local-apply` |

The AWS SDK also reads `AWS_REGION`, the `AWS_*` keys and, for Floci, `AWS_ENDPOINT_URL`.

## Search

```sh
curl 'localhost:8084/search?q=coldpay&city=dhaka&max_price=6000'
```

```json
{"events":[{"id":1,"name":"Coldplay Live","venue_name":"City Arena","city":"Dhaka","starts_at":"2030-03-01T19:00:00Z","min_price":5000}]}
```

No matches gives `{"events":[]}`.

| Parameter | Rule |
|---|---|
| `q` | Matches `name` (ranked higher) and `venue_name` with typo tolerance, and the start of words in `name`. A typo inside a half-typed word is not matched. At most 100 characters. |
| `city`, `category` | Exact value, any letter case. At most 100 characters. |
| `from`, `to` | RFC 3339 times, both inclusive. Write `+` in an offset as `%2B`. `from` must not be after `to`. |
| `min_price`, `max_price` | Integers from 0, both inclusive. `min_price` must not be above `max_price`. |
| `limit` | Default 20. Values above 50 become 50. |
| `offset` | Default 0. `offset` plus `limit` must be at most 10000. |

An empty parameter counts as not given. Unknown parameters are ignored.

With `q`, results are sorted by relevance, then start time. Without it, by start time.

A successful response carries `Cache-Control: public, s-maxage=30`. A bad parameter returns `400` with code `invalid_param`. An OpenSearch failure returns `500` with code `internal`.

## Index

The index is `events_v1`, reached only through the alias `events`. Setup checks the alias, so it does nothing once the alias exists, even if it later points to a newer index.

| Field | Type |
|---|---|
| `name` | `text`, with subfield `name.edge` for autocomplete (edge n-grams of 2 to 20 characters) |
| `venue_name` | `text` |
| `city` | `keyword` |
| `category` | `keyword` |
| `starts_at` | `date` |
| `min_price` | `integer` |

The event id is the document `_id`.

## Reindex

```sh
make reindex
```

Rebuilds the whole index from the Event Service `GET /internal/events` list, with no search downtime. It builds `events_vN+1` next to the live `events_vN`, moves the `events` alias to it in one step, waits for the grace period, then deletes `events_vN`. Run the service once first, because the command needs an existing `events` alias.

| Variable | Default |
|---|---|
| `SEARCH_OPENSEARCH_URL` | `http://localhost:9200` |
| `SEARCH_EVENT_URL` | `http://localhost:8081` |
| `SEARCH_REINDEX_GRACE` | `5m`, a Go duration such as `30s` |

It prints `events read=N indexed=N errors=N` and exits with 1 on failure. A failure before the swap, including any rejected document, deletes the half-built index and leaves the old index and alias untouched. Press Ctrl-C during the grace wait and the old index stays behind. Delete it by hand with `DELETE /events_vN`.

Two gaps. An event created or updated while the reindex runs lands only in the old index, so run it in a quiet period or run it again. New documents start at version 1, because the list has no version, so a redelivered old `event.updated` message can overwrite a newer document.

## Messages

The service reads `event.created` and `event.updated` from `search-index-q`. Each message holds the whole event, so it replaces the document. `min_price` is the lowest seat price.

A message is deleted once it is indexed, or skipped because the index already holds the same or a newer version. There is no `processed_messages` table: versioning makes repeats harmless.

A message that fails stays in the queue. After 5 receives it moves to `search-index-q-dlq`, and other messages continue. A long OpenSearch outage (about 5 minutes with the 60 second visibility timeout) therefore sends good messages there too. Once OpenSearch is back, redrive the dead-letter queue to `search-index-q`.

## Versioning

Upserts use OpenSearch external versioning with the event's version. A write with the same or a lower version is skipped without an error, so duplicate and out-of-order messages are harmless. Delete ignores versions, so a late update could bring a deleted event back. Nothing deletes events today.

## Why plain `net/http`

The store makes only a few kinds of request, so the official OpenSearch client would add a dependency for very little code.

## Test

`go test ./services/search/...` needs Docker for the OpenSearch and Floci containers.
