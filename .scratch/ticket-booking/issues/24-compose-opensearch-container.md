# 24: Compose: OpenSearch container

**What to build:** `make up` also starts a local search engine.

**Blocked by:** 02 Docker Compose base stack

**Status:** ready-for-agent

- [ ] Compose service `opensearch` single node, security disabled for local use, health check on cluster health
- [ ] Port 9200 documented. Memory limit set so it fits a laptop
- [ ] `curl localhost:9200` returns cluster info after `make up`
