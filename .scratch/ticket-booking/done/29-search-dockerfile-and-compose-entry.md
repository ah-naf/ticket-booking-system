# 29: Search: Dockerfile and compose entry

**What to build:** `make up` also starts the Search Service.

**Blocked by:** 26 Search: search endpoint

**Status:** done

- [x] Dockerfile and compose service `search` on port 8084, depends on healthy OpenSearch and Floci
- [x] `curl 'localhost:8084/search?q=test'` returns 200 after `make up`
- [x] Gateway routing for `/search` is added in the gateway config. `curl localhost:8080/search?q=test` works
- [x] `make image-search` builds the image
