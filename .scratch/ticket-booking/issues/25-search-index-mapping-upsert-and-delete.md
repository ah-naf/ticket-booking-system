# 25: Search: index mapping, upsert and delete

**What to build:** The Search Service can store an event document and replace it safely, even if updates arrive out of order.

**Blocked by:** 03 Shared service bootstrap (`pkg/service`), 24 Compose: OpenSearch container

**Status:** ready-for-agent

- [ ] New service under `services/search/` using the shared bootstrap
- [ ] On start it creates index `events_v1` with alias `events` if missing. Mapping: `name` text with `edge_ngram` subfield for autocomplete, `venue_name` text, `city` and `category` keyword, `starts_at` date, `min_price` integer
- [ ] Upsert by `event_id` using external versioning, so an older update never overwrites a newer one (test)
- [ ] Delete by `event_id`
- [ ] Uses the official OpenSearch Go client or plain `net/http` calls against the REST API. Pick one and note why in the service README
- [ ] Integration tests against the OpenSearch container
