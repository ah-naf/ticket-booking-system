# 25: Search: index mapping, upsert and delete

**What to build:** The Search Service can store an event document and replace it safely, even if updates arrive out of order.

**Blocked by:** 03 Shared service bootstrap (`pkg/service`), 24 Compose: OpenSearch container

**Status:** done

- [x] New service under `services/search/` using the shared bootstrap
- [x] On start it creates index `events_v1` with alias `events` if missing. Mapping: `name` text with `edge_ngram` subfield for autocomplete, `venue_name` text, `city` and `category` keyword, `starts_at` date, `min_price` integer
- [x] Upsert by `event_id` using external versioning, so an older update never overwrites a newer one (test)
- [x] Delete by `event_id`
- [x] Uses the official OpenSearch Go client or plain `net/http` calls against the REST API. Pick one and note why in the service README
- [x] Integration tests against the OpenSearch container
