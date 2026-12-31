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
