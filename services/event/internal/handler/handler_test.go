package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"ticketbooking/pkg/db/dbtest"
	"ticketbooking/pkg/outbox"
	"ticketbooking/services/event/internal/domain"
	"ticketbooking/services/event/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
)

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t, "event", store.Migrations())
	if err := outbox.Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestCreateEvent(t *testing.T) {
	mux := http.NewServeMux()
	New(store.New(newPool(t))).Register(mux)

	body := `{"name":"Rock Night","venue":"City Arena","city":"Dhaka","category":"concert","starts_at":"2030-03-01T19:00:00Z","seats":[{"label":"A1","price":5000},{"label":"A2","price":5000}]}`
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/events", strings.NewReader(body)))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"id":1`) {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}

	for _, bad := range []string{"{", `{"name":"x"}`} {
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/events", strings.NewReader(bad)))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error"`) {
			t.Fatalf("%s: got %d %s", bad, w.Code, w.Body)
		}
	}
}

func TestGetEvent(t *testing.T) {
	mux := http.NewServeMux()
	New(store.New(newPool(t))).Register(mux)
	body := `{"name":"Rock Night","venue":"City Arena","city":"Dhaka","category":"concert","starts_at":"2030-03-01T19:00:00Z","seats":[{"label":"A1","price":5000},{"label":"A2","price":6000}]}`
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/events", strings.NewReader(body)))

	get := func(path, inm string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if inm != "" {
			r.Header.Set("If-None-Match", inm)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}

	w := get("/events/1", "")
	var got domain.Event
	json.Unmarshal(w.Body.Bytes(), &got)
	want := domain.Event{ID: 1, Name: "Rock Night", Venue: "City Arena", City: "Dhaka", Category: "concert",
		StartsAt: time.Date(2030, 3, 1, 19, 0, 0, 0, time.UTC), Seats: []domain.Seat{{Label: "A1", Price: 5000}, {Label: "A2", Price: 6000}}, UpdatedAt: got.UpdatedAt}
	if w.Code != http.StatusOK || got.UpdatedAt.IsZero() || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "public, s-maxage=60, stale-while-revalidate=300, stale-if-error=3600" {
		t.Errorf("Cache-Control: %q", cc)
	}
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}

	if w := get("/events/1", etag); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("matching ETag: got %d %q", w.Code, w.Body)
	}
	if w := get("/events/1", `"other"`); w.Code != http.StatusOK {
		t.Errorf("stale ETag: got %d", w.Code)
	}
	for _, path := range []string{"/events/999", "/events/abc"} {
		if w := get(path, ""); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%s: got %d %s", path, w.Code, w.Body)
		}
	}
}

func TestUpdateEvent(t *testing.T) {
	mux := http.NewServeMux()
	New(store.New(newPool(t))).Register(mux)
	create := `{"name":"Rock Night","venue":"City Arena","city":"Dhaka","category":"concert","starts_at":"2030-03-01T19:00:00Z","seats":[{"label":"A1","price":5000}]}`
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/events", strings.NewReader(create)))

	do := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	read := func(w *httptest.ResponseRecorder) (e domain.Event) {
		json.Unmarshal(w.Body.Bytes(), &e)
		return
	}

	before := do("GET", "/events/1", "")
	const update = `{"name":"Jazz Night","venue":"Old Hall","city":"Chattogram","category":"jazz","starts_at":"2031-04-02T20:00:00Z"}`
	w := do("PUT", "/events/1", update)
	got := read(w)
	if w.Code != http.StatusOK || got.Name != "Jazz Night" || got.Venue != "Old Hall" || got.City != "Chattogram" ||
		got.Category != "jazz" || got.StartsAt.Year() != 2031 || len(got.Seats) != 1 {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if !got.UpdatedAt.After(read(before).UpdatedAt) {
		t.Error("updated_at did not change")
	}
	after := do("GET", "/events/1", "")
	if after.Header().Get("ETag") == before.Header().Get("ETag") || read(after).Name != "Jazz Night" {
		t.Errorf("read after update: etag %q vs %q, body %s", before.Header().Get("ETag"), after.Header().Get("ETag"), after.Body)
	}

	if w := do("PUT", "/events/999", update); w.Code != http.StatusNotFound {
		t.Errorf("unknown id: got %d", w.Code)
	}
	for name, body := range map[string]string{
		"invalid json": "{",
		"empty name":   `{"name":"","venue":"v","city":"c","category":"k","starts_at":"2031-04-02T20:00:00Z"}`,
		"past start":   `{"name":"n","venue":"v","city":"c","category":"k","starts_at":"2001-04-02T20:00:00Z"}`,
		"seats":        `{"name":"n","venue":"v","city":"c","category":"k","starts_at":"2031-04-02T20:00:00Z","seats":[{"label":"B1","price":1}]}`,
	} {
		if w := do("PUT", "/events/1", body); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%s: got %d %s", name, w.Code, w.Body)
		}
	}
	if w := do("GET", "/events/1", ""); read(w).Name != "Jazz Night" {
		t.Error("failed update changed the event")
	}
}

func TestListEvents(t *testing.T) {
	st := store.New(newPool(t))
	mux := http.NewServeMux()
	New(st).Register(mux)
	for i := 1; i <= 250; i++ {
		e := domain.Event{Name: fmt.Sprintf("event %d", i), Venue: "v", City: "c", Category: "k", StartsAt: time.Now().Add(time.Hour),
			Seats: []domain.Seat{{Label: "B1", Price: 900 + i}, {Label: "A1", Price: 100 + i}}}
		if _, err := st.Create(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}

	type page struct {
		Events      []domain.Summary `json:"events"`
		NextAfterID *int64           `json:"next_after_id"`
	}
	fetch := func(query string) (int, page) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/internal/events"+query, nil))
		var p page
		json.Unmarshal(w.Body.Bytes(), &p)
		return w.Code, p
	}

	var ids []int64
	var sizes []int
	query := "?limit=100"
	for {
		code, p := fetch(query)
		if code != http.StatusOK {
			t.Fatalf("%s: got %d", query, code)
		}
		sizes = append(sizes, len(p.Events))
		for _, e := range p.Events {
			ids = append(ids, e.ID)
		}
		if p.NextAfterID == nil {
			break
		}
		query = fmt.Sprintf("?limit=100&after_id=%d", *p.NextAfterID)
	}
	if !reflect.DeepEqual(sizes, []int{100, 100, 50}) || len(ids) != 250 {
		t.Fatalf("page sizes %v, %d ids", sizes, len(ids))
	}
	for i, id := range ids {
		if id != int64(i+1) {
			t.Fatalf("ids[%d] = %d, want %d", i, id, i+1)
		}
	}

	_, p := fetch("?limit=1")
	if e := p.Events[0]; e.Name != "event 1" || e.VenueName != "v" || e.City != "c" || e.Category != "k" || e.MinPrice != 101 || e.StartsAt.IsZero() {
		t.Errorf("item: %+v", e)
	}
	if _, p := fetch(""); len(p.Events) != 100 {
		t.Errorf("default limit: got %d", len(p.Events))
	}
	if _, p := fetch("?limit=9999"); len(p.Events) != 250 {
		t.Errorf("limit clamped to 500: got %d", len(p.Events))
	}
	for _, bad := range []string{"?limit=0", "?limit=x", "?after_id=-1", "?after_id=x"} {
		if code, _ := fetch(bad); code != http.StatusBadRequest {
			t.Errorf("%s: got %d", bad, code)
		}
	}
}
