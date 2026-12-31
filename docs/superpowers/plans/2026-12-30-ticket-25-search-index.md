# Ticket 25: Search: index mapping, upsert and delete

Ticket: `.scratch/ticket-booking/issues/25-search-index-mapping-upsert-and-delete.md`

You write the production code. This plan gives the tests (complete, runnable) and describes the code in words. The tests were run green against a throwaway implementation kept outside the repo. The upsert test also fails when I break the versioning on purpose.

This ticket is the requests you tried by hand while learning, written in Go: create an index with a mapping and an alias, write a document with an external version, delete a document. If any of them is unclear, try it with `curl` against the compose OpenSearch first.

## Scope

In: the new `services/search` service with a store that sets up the index and alias, upserts a document with an external version, and deletes a document. The service starts, sets up the index and serves `/healthz`.

Out (later tickets): the `/search` endpoint (26), consuming `event.created` and `event.updated` (27), the reindex command (28), the Dockerfile and compose entry (29).

## Decisions

- **HTTP client: plain `net/http`.** The ticket allows either. The store makes three kinds of call (create the index, put a document, delete a document), so the official client would add a dependency for about forty lines of work. Write the reason in `services/search/README.md`, the ticket asks for that.
- **Layout like the other services:** `services/search/cmd/main.go` and `services/search/internal/store/store.go`. The store holds the index logic. No handler package yet, `/healthz` comes from `pkg/service`.
- **Names:** env vars `SEARCH_OPENSEARCH_URL` (default `http://localhost:9200`) and `SEARCH_ADDR` (default `:8084`, the port ticket 29 uses), the same prefix style as `EVENT_DATABASE_URL` and `WAITINGROOM_ADDR`.
- **The document has no id field.** The event id is the document `_id`, so `Doc` holds only `name`, `venue_name`, `city`, `category`, `starts_at`, `min_price`. Computing `min_price` from the seat list is ticket 27's job.
- **Versions must be positive.** The event service starts at 1. Reject id or version of 0 or below before any network call.

## What the store looks like (the interface the tests use)

- `type Doc struct`: `Name`, `VenueName`, `City`, `Category string`, `StartsAt time.Time`, `MinPrice int`, with JSON names `name`, `venue_name`, `city`, `category`, `starts_at`, `min_price`. **Keep it comparable** (no slices or maps): a test compares two `Doc` values with `!=`.
- `func New(baseURL string) *Store`
- `func (s *Store) Setup(ctx context.Context) error`
- `func (s *Store) Upsert(ctx context.Context, id, version int64, d Doc) (applied bool, err error)`
- `func (s *Store) Delete(ctx context.Context, id int64) error`

## Gotchas

1. **Create the index and its alias in one request.** The create-index body accepts an `aliases` section, so `events_v1` and the alias `events` appear together. There is no moment with an index and no alias.
2. **`Setup` checks the alias, not the index name.** Send `HEAD /_alias/events`. If it answers 200, do nothing. Ticket 28 later moves the alias to `events_v2`, and a check for `events_v1` would then wrongly create it again.
3. **Two instances starting together.** The second create fails with HTTP 400 and `resource_already_exists_exception`. Treat that as success.
4. **Always read and write through the alias `events`**, never `events_v1` directly. A write through an alias works only while it points to exactly one index, which ticket 28's swap keeps true.
5. **Mapping** (from `ARCHITECTURE.md`):
   - `name`: `text`, with a subfield `edge` (type `text`) that uses a custom analyzer at index time and a plain one at search time.
   - `venue_name`: `text`. `city` and `category`: `keyword`. `starts_at`: `date`. `min_price`: `integer`.
   - Index-time analyzer `edge_idx`: standard tokenizer, `lowercase` filter, then an `edge_ngram` filter with `min_gram` 2 and `max_gram` 15. Search-time analyzer `edge_search`: standard tokenizer and `lowercase` only. Without the second one, the query `cold` would itself be cut into prefixes and match too much.
   - Try the request with `curl` against the compose OpenSearch first, and use `POST events_v1/_analyze` with analyzer `edge_idx` to see the tokens (`ro`, `roc`, `rock`).
6. **External versioning.** Write with `PUT /events/_doc/{id}?version_type=external&version={n}`. HTTP 200 or 201 means applied. HTTP **409** means the stored version is the same or higher. That is not an error: return `applied=false` and a nil error. Any other status is an error. A repeated version also gets 409, so a duplicate message is skipped for free. Ticket 27 will acknowledge the message when `applied` is false.
7. **Delete.** `DELETE /events/_doc/{id}`. 200 and 404 are both success, so deleting twice is fine. Delete does not use versions, and nothing deletes events today, so a late old update could bring a deleted event back. Not handled on purpose.
8. **HTTP client:** make your own `http.Client` with a timeout (the default client has none), pass the `ctx` to every request, and read the response body through `io.LimitReader` (1 MiB is plenty). Put the status code and body in the error text.
9. **Build the URL from the int64 id with `strconv`.** No user-supplied string goes into a path.
10. **Search is not instant.** A write becomes searchable after about a second (a refresh). A `GET /events/_doc/{id}` sees it at once. That is why the autocomplete test calls `_refresh` and the others read by id.
11. **`main.go` fails fast.** If `Setup` fails at startup, `log.Fatal`. The compose `depends_on` on a healthy OpenSearch comes in ticket 29.
12. **Caller's job:** pass `StartsAt` in UTC.

## Steps (TDD order)

### 1. Test helper `pkg/opensearchtest/opensearchtest.go`

Test helper, so it is written out. It starts one OpenSearch container per test process (not per test), because startup takes about 5 seconds and the tests are quick. The testcontainers reaper removes the container when the test binary exits (I checked: nothing was left running). The image tag matches `docker-compose.yml`, keep the two in step.

```go
// Package opensearchtest gives tests a throwaway OpenSearch node. It needs Docker.
package opensearchtest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	once sync.Once
	url  string
	err  error
)

// URL returns the address of one node that all tests in the process share, starting it on first use.
// Starting takes about 20 seconds, so tests must clean up the indexes they create. The testcontainers
// reaper removes the container when the test binary exits.
func URL(t *testing.T) string {
	t.Helper()
	once.Do(func() { url, err = start() })
	if err != nil {
		t.Fatal(err)
	}
	return url
}

func start() (string, error) {
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "opensearchproject/opensearch:2.19.3",
			ExposedPorts: []string{"9200/tcp"},
			Env: map[string]string{
				"discovery.type":          "single-node",
				"DISABLE_SECURITY_PLUGIN": "true",
				"OPENSEARCH_JAVA_OPTS":    "-Xms512m -Xmx512m",
			},
			WaitingFor: wait.ForHTTP("/_cluster/health?wait_for_status=yellow&timeout=5s").WithPort("9200/tcp").WithStartupTimeout(120 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		return "", err
	}
	return c.PortEndpoint(ctx, "9200/tcp", "http")
}
```

### 2. Tests `services/search/internal/store/store_test.go`

They do not compile until the store exists. Add the types and methods with empty bodies that return an error first, so you see the tests fail for the right reason, then fill them in.

```go
package store

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ticketbooking/pkg/opensearchtest"
)

func call(t *testing.T, method, url, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// newStore returns a Store on the shared node with no events_v1 index, so every test starts clean.
func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	url := opensearchtest.URL(t)
	if code, body := call(t, "DELETE", url+"/events_v1", ""); code != 200 && code != 404 {
		t.Fatalf("delete events_v1: %d %s", code, body)
	}
	return New(url), url
}

func doc(name string) Doc {
	return Doc{Name: name, VenueName: "City Arena", City: "Dhaka", Category: "concert",
		StartsAt: time.Date(2030, 3, 1, 19, 0, 0, 0, time.UTC), MinPrice: 5000}
}

type stored struct {
	Found   bool  `json:"found"`
	Version int64 `json:"_version"`
	Source  Doc   `json:"_source"`
}

func get(t *testing.T, url, id string) stored {
	t.Helper()
	_, body := call(t, "GET", url+"/events/_doc/"+id, "")
	var s stored
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return s
}

func TestSetupCreatesMappedIndexWithAlias(t *testing.T) {
	s, url := newStore(t)
	if err := s.Setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if code, body := call(t, "GET", url+"/_alias/events", ""); code != 200 || !strings.Contains(body, "events_v1") {
		t.Fatalf("alias events: %d %s", code, body)
	}

	_, body := call(t, "GET", url+"/events/_mapping", "")
	var m map[string]struct {
		Mappings struct {
			Properties map[string]struct {
				Type   string                           `json:"type"`
				Fields map[string]struct{ Type string } `json:"fields"`
			} `json:"properties"`
		} `json:"mappings"`
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	props := m["events_v1"].Mappings.Properties
	for field, want := range map[string]string{"name": "text", "venue_name": "text", "city": "keyword", "category": "keyword", "starts_at": "date", "min_price": "integer"} {
		if got := props[field].Type; got != want {
			t.Errorf("%s: type %q, want %q", field, got, want)
		}
	}
	if got := props["name"].Fields["edge"].Type; got != "text" {
		t.Errorf("name.edge: type %q, want text", got)
	}
}

func TestNameEdgeSubfieldMatchesWordPrefixes(t *testing.T) {
	s, url := newStore(t)
	ctx := context.Background()
	if err := s.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Upsert(ctx, 1, 1, doc("Coldplay Live")); err != nil {
		t.Fatal(err)
	}
	call(t, "POST", url+"/events/_refresh", "")
	hits := func(q string) int {
		_, body := call(t, "POST", url+"/events/_search", `{"query":{"match":{"name.edge":"`+q+`"}}}`)
		var r struct {
			Hits struct{ Total struct{ Value int } }
		}
		json.Unmarshal([]byte(body), &r)
		return r.Hits.Total.Value
	}
	if hits("cold") != 1 || hits("live") != 1 {
		t.Error("a prefix of any word in the name should match")
	}
	if hits("xyz") != 0 {
		t.Error("an unrelated prefix should not match")
	}
}

func TestSetupTwiceKeepsTheIndexAndItsData(t *testing.T) {
	s, url := newStore(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := s.Setup(ctx); err != nil {
			t.Fatalf("setup %d: %v", i+1, err)
		}
		if i == 0 {
			if _, err := s.Upsert(ctx, 1, 1, doc("Rock Night")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !get(t, url, "1").Found {
		t.Error("second Setup lost the document")
	}
}

func TestUpsertStoresTheDocumentUnderTheEventID(t *testing.T) {
	s, url := newStore(t)
	ctx := context.Background()
	if err := s.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	applied, err := s.Upsert(ctx, 42, 3, doc("Rock Night"))
	if err != nil || !applied {
		t.Fatalf("applied=%v err=%v", applied, err)
	}
	got := get(t, url, "42")
	if !got.Found || got.Version != 3 {
		t.Fatalf("found=%v version=%d, want found at version 3", got.Found, got.Version)
	}
	if want := doc("Rock Night"); got.Source != want {
		t.Errorf("source %+v, want %+v", got.Source, want)
	}
}

func TestOlderVersionNeverOverwritesNewer(t *testing.T) {
	s, url := newStore(t)
	ctx := context.Background()
	if err := s.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		version int64
		name    string
		applied bool
	}{{2, "new", true}, {1, "old", false}, {2, "same version", false}, {3, "newest", true}}
	for _, st := range steps {
		applied, err := s.Upsert(ctx, 7, st.version, doc(st.name))
		if err != nil || applied != st.applied {
			t.Fatalf("version %d: applied=%v err=%v, want applied=%v and no error", st.version, applied, err, st.applied)
		}
	}
	if got := get(t, url, "7"); got.Source.Name != "newest" || got.Version != 3 {
		t.Errorf("name %q version %d, want newest at 3", got.Source.Name, got.Version)
	}
}

func TestDeleteRemovesTheDocumentAndIgnoresMissingOnes(t *testing.T) {
	s, url := newStore(t)
	ctx := context.Background()
	if err := s.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Upsert(ctx, 5, 1, doc("Rock Night")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.Delete(ctx, 5); err != nil {
			t.Fatalf("delete %d: %v", i+1, err)
		}
	}
	if get(t, url, "5").Found {
		t.Error("document still there after delete")
	}
}

func TestBadInputIsRejectedBeforeAnyRequest(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer srv.Close()
	s := New(srv.URL)
	ctx := context.Background()
	if _, err := s.Upsert(ctx, 0, 1, doc("x")); err == nil {
		t.Error("event id 0: want error")
	}
	if _, err := s.Upsert(ctx, 1, 0, doc("x")); err == nil {
		t.Error("version 0: want error")
	}
	if err := s.Delete(ctx, 0); err == nil {
		t.Error("delete event id 0: want error")
	}
	if calls != 0 {
		t.Errorf("%d requests reached the server, want 0", calls)
	}
}

func TestErrorsWhenOpenSearchIsDown(t *testing.T) {
	s := New("http://127.0.0.1:1")
	ctx := context.Background()
	if err := s.Setup(ctx); err == nil {
		t.Error("Setup: want error")
	}
	if _, err := s.Upsert(ctx, 1, 1, doc("x")); err == nil {
		t.Error("Upsert: want error")
	}
	if err := s.Delete(ctx, 1); err == nil {
		t.Error("Delete: want error")
	}
}
```

### 3. Implement `services/search/internal/store/store.go`

`New` and `do` are done. Below is what each remaining function does, in the order to write them. `s.do(ctx, method, path, body)` returns `(status int, response []byte, err error)`. In every function check `err` first (it means the request never got an answer), then look at `status`. Use the `http.MethodPut` style constants for the method.

#### `Upsert(ctx, id, version, d) (applied bool, err error)`

Stores or replaces the document for event `id`, but only if `version` is higher than the stored one.

1. If `id <= 0` or `version <= 0`, return `false` and an error (`errors.New("event id and version must be positive")`). Do this before any request.
2. `body, err := json.Marshal(d)`. Return the error if any.
3. Build the path with `strconv.FormatInt`: `"/events/_doc/" + <id> + "?version_type=external&version=" + <version>`.
4. `status, resp, err := s.do(ctx, PUT, path, body)`. If `err != nil`, return `false, err`.
5. Look at `status`:
   - `200` (replaced) or `201` (created): return `true, nil`.
   - `409` (stored version is the same or higher): return `false, nil`. This is not an error, it is how a stale message is skipped.
   - anything else: return `false, fmt.Errorf("upsert event %d: status %d: %s", id, status, resp)`.

Tests that need it: `TestUpsertStoresTheDocumentUnderTheEventID`, `TestOlderVersionNeverOverwritesNewer`. The validation part also makes `TestBadInputIsRejectedBeforeAnyRequest` pass.

#### `Delete(ctx, id) error`

Removes the document for event `id`. Deleting something that is not there is fine.

1. If `id <= 0`, return an error before any request.
2. `status, resp, err := s.do(ctx, DELETE, "/events/_doc/" + <id>, nil)`. Return `err` if set.
3. `200` (deleted) or `404` (was not there): return `nil`. Anything else: `fmt.Errorf("delete event %d: status %d: %s", id, status, resp)`.

Tests: `TestDeleteRemovesTheDocumentAndIgnoresMissingOnes`, and the `Delete` line in `TestBadInputIsRejectedBeforeAnyRequest`.

#### `Setup(ctx) error`

Makes sure index `events_v1` exists and the alias `events` points to it. Safe to call on every start.

1. `status, _, err := s.do(ctx, HEAD, "/_alias/events", nil)`. Return `err` if set. (A `HEAD` answer has no body: 200 means the alias exists, 404 means it does not.)
2. If `status == 200`, return `nil`. Nothing to do.
3. Otherwise create the index: `status, resp, err := s.do(ctx, PUT, "/events_v1", []byte(indexBody))`. Return `err` if set.
4. If `status == 200`, return `nil`.
5. If the body contains `resource_already_exists_exception` (another instance created it a moment ago, the answer is HTTP 400), return `nil`. Use `bytes.Contains(resp, []byte("resource_already_exists_exception"))`.
6. Otherwise return `fmt.Errorf("create events_v1: status %d: %s", status, resp)`.

`indexBody` is a package constant holding this request body. It has three top-level keys: `settings` (the two analyzers and the edge filter), `mappings` (the six fields) and `aliases` (creates `events` in the same request). Paste it into `curl -X PUT localhost:9200/events_v1 -H 'Content-Type: application/json' -d '...'` against the compose OpenSearch first to see it work (delete the index afterwards with `curl -X DELETE localhost:9200/events_v1`).

```json
{
  "settings": { "analysis": {
    "filter": { "edge": { "type": "edge_ngram", "min_gram": 2, "max_gram": 15 } },
    "analyzer": {
      "edge_idx":    { "tokenizer": "standard", "filter": ["lowercase", "edge"] },
      "edge_search": { "tokenizer": "standard", "filter": ["lowercase"] } } } },
  "mappings": { "properties": {
    "name": { "type": "text", "fields": { "edge": { "type": "text", "analyzer": "edge_idx", "search_analyzer": "edge_search" } } },
    "venue_name": { "type": "text" },
    "city":       { "type": "keyword" },
    "category":   { "type": "keyword" },
    "starts_at":  { "type": "date" },
    "min_price":  { "type": "integer" } } },
  "aliases": { "events": {} }
}
```

In Go, a raw string constant (backticks) holds it as it is.

Tests: `TestSetupCreatesMappedIndexWithAlias`, `TestNameEdgeSubfieldMatchesWordPrefixes`, `TestSetupTwiceKeepsTheIndexAndItsData`.

#### Which tests go green after which function

| After you write | These pass |
|---|---|
| validation in `Upsert` and `Delete` | `TestBadInputIsRejectedBeforeAnyRequest` |
| `Setup` | the three `Setup`/mapping tests |
| `Upsert` | `TestUpsertStores...`, `TestOlderVersion...` (`TestSetupTwice...` and `TestNameEdge...` need it too) |
| `Delete` | `TestDelete...`, and `TestErrorsWhenOpenSearchIsDown` (all three methods must return `err`) |

Run `go test ./services/search/... -v` after each function. Needs Docker, the first run starts the OpenSearch container.

### 4. `services/search/cmd/main.go`

Same shape as the waitingroom `main.go`: `service.Env` for the two variables, `store.New(url).Setup(ctx)` (`log.Fatal` on error), a `ServeMux` with `GET /healthz` using `service.Healthz`, then `service.Run(ctx, addr, mux, 10*time.Second)`. No handler yet.

### 5. `services/search/README.md`

Short, like the other service READMEs: what the service does so far, the two env variables with defaults, how to run (`docker compose up -d --wait opensearch`, then `go run ./services/search/cmd`), the index and alias names, the mapping table, the versioning rule (stale writes are skipped), and the note on why plain `net/http` (the ticket requires it). Add `.env.example` lines for the two variables.

### 6. Manual check

1. `docker compose up -d --wait opensearch` (skip if it is running).
2. Remove any old index: `curl -X DELETE localhost:9200/events_v1`.
3. `go run ./services/search/cmd`, then in another terminal:
   - `curl localhost:8084/healthz` returns 200.
   - `curl localhost:9200/_alias/events` shows `events_v1`.
   - `curl 'localhost:9200/events_v1/_mapping?pretty'` shows the six fields and the `name.edge` subfield.
4. Stop the service and start it again. No error, and the index is not recreated.
5. Practise the upsert by hand with `curl` as in the guide: `PUT 'localhost:9200/events/_doc/1?version_type=external&version=2'`, then version 1 and see the 409. Clean up with `curl -X DELETE localhost:9200/events_v1`.

### 7. Finish

`make lint && make test`, tick the ticket boxes, move it to `done/`, delete this plan file.

## Skipped on purpose

- The official OpenSearch Go client: not needed for three calls.
- Retrying `Setup` at startup: compose will wait for a healthy OpenSearch (ticket 29).
- A `Get` method on the store: the tests read documents with plain HTTP, and the search endpoint is ticket 26.
- Versioned delete: no feature deletes events yet.
- A `make` target and a Dockerfile: ticket 29.
