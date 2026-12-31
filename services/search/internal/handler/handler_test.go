package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"ticketbooking/pkg/opensearchtest"
	"ticketbooking/services/search/internal/store"
)

func send(t *testing.T, method, url string) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func on(month time.Month) time.Time { return time.Date(2030, month, 1, 19, 0, 0, 0, time.UTC) }

// seeded returns the search routes over a fresh index:
//
//	id  name            venue          city        category  month  min_price
//	1   Coldplay Live   City Arena     Dhaka       concert   March  5000
//	2   Rock Night      River Hall     Chittagong  concert   April  2000
//	3   Comedy Evening  City Arena     Dhaka       comedy    May    1000
//	4   Arena Legends   North Stadium  Sylhet      sports    June   8000
func seeded(t *testing.T) http.Handler {
	t.Helper()
	url := opensearchtest.URL(t)
	send(t, http.MethodDelete, url+"/events_v1")
	s := store.New(url)
	ctx := context.Background()
	if err := s.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	for i, d := range []store.Doc{
		{Name: "Coldplay Live", VenueName: "City Arena", City: "Dhaka", Category: "concert", StartsAt: on(3), MinPrice: 5000},
		{Name: "Rock Night", VenueName: "River Hall", City: "Chittagong", Category: "concert", StartsAt: on(4), MinPrice: 2000},
		{Name: "Comedy Evening", VenueName: "City Arena", City: "Dhaka", Category: "comedy", StartsAt: on(5), MinPrice: 1000},
		{Name: "Arena Legends", VenueName: "North Stadium", City: "Sylhet", Category: "sports", StartsAt: on(6), MinPrice: 8000},
	} {
		if _, err := s.Upsert(ctx, int64(i+1), 1, d); err != nil {
			t.Fatal(err)
		}
	}
	send(t, http.MethodPost, url+"/events/_refresh")
	mux := http.NewServeMux()
	New(s).Register(mux)
	return mux
}

func get(h http.Handler, query string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/search?"+query, nil))
	return rec
}

func ids(t *testing.T, h http.Handler, query string) []int64 {
	t.Helper()
	rec := get(h, query)
	if rec.Code != http.StatusOK {
		t.Fatalf("%q: status %d: %s", query, rec.Code, rec.Body)
	}
	var body struct{ Events []store.Summary }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	out := []int64{}
	for _, e := range body.Events {
		out = append(out, e.ID)
	}
	return out
}

type query struct {
	query string
	want  []int64
}

func check(t *testing.T, h http.Handler, cases []query) {
	t.Helper()
	for _, c := range cases {
		if got := ids(t, h, c.query); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: ids %v, want %v", c.query, got, c.want)
		}
	}
}

func TestResponseShape(t *testing.T) {
	rec := get(seeded(t), "q=coldplay")
	want := `{"events":[{"id":1,"name":"Coldplay Live","venue_name":"City Arena","city":"Dhaka","starts_at":"2030-03-01T19:00:00Z","min_price":5000}]}`
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
		t.Errorf("status %d body %s\nwant 200 %s", rec.Code, rec.Body, want)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, s-maxage=30" {
		t.Errorf("Cache-Control %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type %q", got)
	}
}

func TestTextQuery(t *testing.T) {
	check(t, seeded(t), []query{
		{"q=coldpay", []int64{1}},         // typo
		{"q=cold", []int64{1}},            // start of a word
		{"q=river", []int64{2}},           // venue
		{"q=arena", []int64{4, 1, 3}},     // name beats venue, then earlier start first
		{"q=%20%20", []int64{1, 2, 3, 4}}, // blank q is no q
		{"", []int64{1, 2, 3, 4}},         // by start time
		{"q=zzzzzz", []int64{}},
		{"q=%22%29+OR+%2A%3A%2A", []int64{}}, // query syntax is plain text
	})
}

func TestEmptyResultIsAnEmptyArray(t *testing.T) {
	rec := get(seeded(t), "city=Nowhere")
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != `{"events":[]}` {
		t.Errorf("status %d body %s", rec.Code, got)
	}
}

func TestFilters(t *testing.T) {
	check(t, seeded(t), []query{
		{"city=Dhaka", []int64{1, 3}},
		{"city=dhaka", []int64{1, 3}},
		{"category=concert", []int64{1, 2}},
		{"from=2030-04-01T19:00:00Z", []int64{2, 3, 4}},        // inclusive
		{"to=2030-04-01T19:00:00Z", []int64{1, 2}},             // inclusive
		{"from=2030-04-02T01:00:00%2B06:00", []int64{2, 3, 4}}, // same instant with an offset
		{"min_price=2000", []int64{1, 2, 4}},
		{"max_price=2000", []int64{2, 3}},
		{"min_price=0&max_price=0", []int64{}},
		{"city=Dhaka&category=concert&max_price=5000", []int64{1}},
		{"q=arena&city=Dhaka", []int64{1, 3}},
		{"city=&from=&min_price=&limit=", []int64{1, 2, 3, 4}}, // empty means not given
	})
}

func TestPaging(t *testing.T) {
	check(t, seeded(t), []query{
		{"limit=3", []int64{1, 2, 3}},
		{"limit=3&offset=3", []int64{4}},
		{"offset=4", []int64{}},
		{"limit=1000", []int64{1, 2, 3, 4}}, // capped, not rejected
		{"offset=9980", []int64{}},          // last allowed page
	})
}

func TestLimitDefaultsAndCap(t *testing.T) {
	for _, c := range []struct {
		query string
		want  int
	}{{"", 20}, {"limit=7", 7}, {"limit=50", 50}, {"limit=51", 50}} {
		p, err := parse(c.query)
		if err != nil || p.Limit != c.want {
			t.Errorf("%q: limit %d err %v, want %d", c.query, p.Limit, err, c.want)
		}
	}
}

func TestBadParametersAreRejectedWithoutSearching(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer srv.Close()
	mux := http.NewServeMux()
	New(store.New(srv.URL)).Register(mux)

	for _, q := range []string{
		"limit=0", "limit=-1", "limit=abc",
		"offset=-1", "offset=abc", "offset=9981", "offset=9223372036854775807",
		"min_price=-1", "max_price=1.5", "min_price=2147483648", "min_price=10&max_price=5",
		"from=2030-04-01", "to=tomorrow", "from=2030-04-01T19:00:00+06:00", "from=2030-05-01T00:00:00Z&to=2030-04-01T00:00:00Z",
		"q=" + strings.Repeat("a", 101), "city=" + strings.Repeat("a", 101), "category=" + strings.Repeat("a", 101),
		"q=%zz",
	} {
		req := httptest.NewRequest(http.MethodGet, "/search", nil)
		req.URL.RawQuery = q
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != 400 || !strings.HasPrefix(rec.Body.String(), `{"error":{"code":"invalid_param"`) {
			t.Errorf("%q: status %d body %s", q, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Cache-Control"); got != "" {
			t.Errorf("%q: error response has Cache-Control %q", q, got)
		}
	}
	if calls != 0 {
		t.Errorf("%d requests reached OpenSearch, want 0", calls)
	}
}

func TestOpenSearchFailureIsA500(t *testing.T) {
	mux := http.NewServeMux()
	New(store.New("http://127.0.0.1:1")).Register(mux)
	rec := get(mux, "q=x")
	if rec.Code != 500 || strings.TrimSpace(rec.Body.String()) != `{"error":{"code":"internal","message":"internal error"}}` {
		t.Errorf("status %d body %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "" {
		t.Errorf("Cache-Control %q", got)
	}
}
