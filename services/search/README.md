# Search service

Owns the OpenSearch index of events. It creates the index on start and serves `GET /search` and `GET /healthz`. Its store can upsert and delete event documents. The event consumer and the container come in later tickets.

## Run

```sh
docker compose up -d --wait opensearch
go run ./services/search/cmd
curl localhost:8084/healthz
```

The service exits if it cannot set up the index.

## Configuration

| Variable | Default |
|---|---|
| `SEARCH_OPENSEARCH_URL` | `http://localhost:9200` |
| `SEARCH_ADDR` | `:8084` |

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

## Versioning

Upserts use OpenSearch external versioning with the event's version. A write with the same or a lower version is skipped without an error, so duplicate and out-of-order messages are harmless. Delete ignores versions, so a late update could bring a deleted event back. Nothing deletes events today.

## Why plain `net/http`

The store makes only a few kinds of request, so the official OpenSearch client would add a dependency for very little code.

## Test

`go test ./services/search/...` needs Docker for the OpenSearch container.
