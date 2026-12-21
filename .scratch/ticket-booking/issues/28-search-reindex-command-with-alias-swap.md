# 28: Search: reindex command with alias swap

**What to build:** An operator can rebuild the whole index from the source of truth with no search downtime.

**Blocked by:** 10 Event Service: internal event list for reindexing, 26 Search: search endpoint

**Status:** ready-for-agent

- [ ] `go run ./services/search/cmd/reindex` (also `make reindex`) builds `events_vN+1` by paging through the Event Service internal list endpoint
- [ ] Switches the `events` alias to the new index in one atomic step, then deletes the old index after a configurable grace period
- [ ] Search keeps answering during the run (test issues queries while reindexing)
- [ ] A failure midway leaves the old index and alias untouched
- [ ] Prints counts: events read, documents indexed, errors
