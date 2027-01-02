package reindex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ticketbooking/pkg/opensearchtest"
	"ticketbooking/services/search/internal/store"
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

func doc(name string) store.Doc {
	return store.Doc{Name: name, VenueName: "City Arena", City: "Dhaka", Category: "concert",
		StartsAt: time.Date(2030, 3, 1, 19, 0, 0, 0, time.UTC), MinPrice: 5000}
}

// reset leaves the shared node with only events_v1 behind the events alias, holding doc 999 ("Stale Show") and doc 1 ("Event 1").
func reset(t *testing.T) (string, *store.Store) {
	t.Helper()
	url := opensearchtest.URL(t)
	for _, idx := range []string{"events_v1", "events_v2", "events_v3"} {
		if code, body := call(t, "DELETE", url+"/"+idx, ""); code != 200 && code != 404 {
			t.Fatalf("delete %s: %d %s", idx, code, body)
		}
	}
	s := store.New(url)
	ctx := context.Background()
	if err := s.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	for id, name := range map[int64]string{999: "Stale Show", 1: "Event 1"} {
		if _, err := s.Upsert(ctx, id, 1, doc(name)); err != nil {
			t.Fatal(err)
		}
	}
	call(t, "POST", url+"/events_v1/_refresh", "")
	return url, s
}

// eventServer fakes GET /internal/events for events 1..n. hook runs before each page (numbered from 1); a non-zero
// return fails that page with the status. Events listed in bad carry a min_price OpenSearch refuses to index.
func eventServer(t *testing.T, n int, hook func(page int) int, bad ...int) string {
	t.Helper()
	var page atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/events" {
			http.NotFound(w, r)
			return
		}
		if hook != nil {
			if code := hook(int(page.Add(1))); code != 0 {
				http.Error(w, "boom", code)
				return
			}
		}
		after, _ := strconv.Atoi(r.URL.Query().Get("after_id"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit < 1 {
			limit = 100
		}
		last := min(after+limit, n)
		items := []map[string]any{}
		for id := after + 1; id <= last; id++ {
			price := 5000
			for _, b := range bad {
				if b == id {
					price = 99999999999
				}
			}
			items = append(items, map[string]any{"id": id, "name": fmt.Sprintf("Event %d", id), "venue_name": "City Arena",
				"city": "Dhaka", "category": "concert", "starts_at": "2030-03-01T19:00:00Z", "min_price": price})
		}
		var next *int
		if last < n {
			next = &last
		}
		json.NewEncoder(w).Encode(map[string]any{"events": items, "next_after_id": next})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func aliasTarget(t *testing.T, url string) string {
	t.Helper()
	_, body := call(t, "GET", url+"/_alias/events", "")
	return body
}

func count(t *testing.T, url string) int {
	t.Helper()
	_, body := call(t, "GET", url+"/events/_count", "")
	var c struct{ Count int }
	if err := json.Unmarshal([]byte(body), &c); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return c.Count
}

func assertUntouched(t *testing.T, url string) {
	t.Helper()
	if body := aliasTarget(t, url); !strings.Contains(body, "events_v1") || strings.Contains(body, "events_v2") {
		t.Fatalf("alias moved or gained a second index: %s", body)
	}
	if code, _ := call(t, "GET", url+"/events_v2", ""); code != 404 {
		t.Fatalf("partial events_v2 left behind: %d", code)
	}
	if _, body := call(t, "GET", url+"/events/_doc/999", ""); !strings.Contains(body, `"found":true`) {
		t.Fatalf("old document lost: %s", body)
	}
}

func TestReindexSwapsAliasAndDropsOldIndex(t *testing.T) {
	url, s := reset(t)
	ev := eventServer(t, 250, nil)

	got, err := Run(context.Background(), Config{OpenSearchURL: url, EventURL: ev})
	if err != nil {
		t.Fatal(err)
	}
	if want := (Counts{Read: 250, Indexed: 250}); got != want {
		t.Fatalf("counts = %+v, want %+v", got, want)
	}
	if body := aliasTarget(t, url); !strings.Contains(body, "events_v2") || strings.Contains(body, "events_v1") {
		t.Fatalf("alias: %s", body)
	}
	if code, _ := call(t, "GET", url+"/events_v1", ""); code != 404 {
		t.Fatalf("events_v1 still exists: %d", code)
	}
	if n := count(t, url); n != 250 {
		t.Fatalf("count = %d, want 250 (stale document must be gone)", n)
	}
	found, err := s.Search(context.Background(), store.Params{Q: "event", Limit: 1})
	if err != nil || len(found) != 1 {
		t.Fatalf("search on new index: %v %v", found, err)
	}
}

func TestReindexTwiceMovesToV3(t *testing.T) {
	url, _ := reset(t)
	ev := eventServer(t, 10, nil)
	for range 2 {
		if _, err := Run(context.Background(), Config{OpenSearchURL: url, EventURL: ev}); err != nil {
			t.Fatal(err)
		}
	}
	if body := aliasTarget(t, url); !strings.Contains(body, "events_v3") || strings.Contains(body, "events_v2") {
		t.Fatalf("alias: %s", body)
	}
	if code, _ := call(t, "GET", url+"/events_v2", ""); code != 404 {
		t.Fatalf("events_v2 still exists: %d", code)
	}
}

func TestReindexReplacesLeftoverTargetIndex(t *testing.T) {
	url, _ := reset(t)
	if code, body := call(t, "PUT", url+"/events_v2", "{}"); code != 200 {
		t.Fatalf("seed leftover: %d %s", code, body)
	}
	ev := eventServer(t, 10, nil)
	if _, err := Run(context.Background(), Config{OpenSearchURL: url, EventURL: ev}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, url); n != 10 {
		t.Fatalf("count = %d, want 10", n)
	}
}

func TestSearchKeepsAnsweringWhileReindexing(t *testing.T) {
	url, s := reset(t)
	ev := eventServer(t, 300, func(int) int { time.Sleep(200 * time.Millisecond); return 0 })

	done := make(chan error, 1)
	go func() {
		_, err := Run(context.Background(), Config{OpenSearchURL: url, EventURL: ev})
		done <- err
	}()

	queries := 0
	for running := true; running; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			running = false
		default:
			found, err := s.Search(context.Background(), store.Params{Q: "event", Limit: 10})
			if err != nil || len(found) == 0 {
				t.Fatalf("query %d during reindex: %v %v", queries, found, err)
			}
			queries++
		}
	}
	if queries < 3 {
		t.Fatalf("only %d queries ran during the reindex", queries)
	}
}

func TestFailureMidwayLeavesOldIndexAndAlias(t *testing.T) {
	url, _ := reset(t)
	ev := eventServer(t, 300, func(page int) int {
		if page == 3 {
			return 500
		}
		return 0
	})

	got, err := Run(context.Background(), Config{OpenSearchURL: url, EventURL: ev})
	if err == nil {
		t.Fatal("want an error when a page fails")
	}
	if got.Read != 200 || got.Indexed != 200 {
		t.Fatalf("counts = %+v, want 200 read and indexed before the failure", got)
	}
	assertUntouched(t, url)
}

func TestRejectedDocumentsAbortWithoutSwap(t *testing.T) {
	url, _ := reset(t)
	ev := eventServer(t, 250, nil, 5)

	got, err := Run(context.Background(), Config{OpenSearchURL: url, EventURL: ev})
	if err == nil {
		t.Fatal("want an error when a document is rejected")
	}
	if want := (Counts{Read: 250, Indexed: 249, Errors: 1}); got != want {
		t.Fatalf("counts = %+v, want %+v", got, want)
	}
	assertUntouched(t, url)
}

func TestOldIndexSurvivesTheGracePeriod(t *testing.T) {
	url, _ := reset(t)
	ev := eventServer(t, 10, nil)

	done := make(chan error, 1)
	go func() {
		_, err := Run(context.Background(), Config{OpenSearchURL: url, EventURL: ev, Grace: time.Second})
		done <- err
	}()

	for deadline := time.Now().Add(10 * time.Second); !strings.Contains(aliasTarget(t, url), "events_v2"); {
		if time.Now().After(deadline) {
			t.Fatal("alias never moved")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if code, _ := call(t, "GET", url+"/events_v1", ""); code != 200 {
		t.Fatalf("events_v1 deleted during the grace period: %d", code)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if code, _ := call(t, "GET", url+"/events_v1", ""); code != 404 {
		t.Fatalf("events_v1 still exists after the grace period: %d", code)
	}
}
