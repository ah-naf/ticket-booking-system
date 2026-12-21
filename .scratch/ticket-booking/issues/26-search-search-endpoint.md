# 26: Search: search endpoint

**What to build:** A user types part of an event name, even with a typo, and gets matching events, filtered and sorted.

**Blocked by:** 25 Search: index mapping, upsert and delete

**Status:** ready-for-agent

- [ ] `GET /search?q=&city=&category=&from=&to=&min_price=&max_price=&limit=&offset=` returns event summaries (id, name, venue, city, start, minimum price)
- [ ] Text query uses `multi_match` on name (boosted) and venue with `fuzziness: AUTO`. `coldpay` finds `Coldplay` (test)
- [ ] Filters apply as non-scoring filters. Sort by relevance, then start time. Without `q`, sort by start time
- [ ] Response header `Cache-Control: public, s-maxage=30`
- [ ] Limit capped at 50. Bad parameters return 400 with the standard error shape
- [ ] Tests with a seeded index cover typo, each filter, empty result, paging
