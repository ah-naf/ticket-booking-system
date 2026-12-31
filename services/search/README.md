# Search service

Owns the OpenSearch index of events. So far it creates the index on start and serves `/healthz`. Its store can upsert and delete event documents. The search endpoint, the event consumer and the container come in later tickets.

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
