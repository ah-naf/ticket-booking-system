package service

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(NewLogger(&buf))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func TestWrapPanicReturnsJSON500AndLogsRequestID(t *testing.T) {
	buf := captureLogs(t)
	h := Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))

	if rec.Code != 500 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	id := rec.Header().Get("X-Request-ID")
	if id == "" {
		t.Fatal("no X-Request-ID header")
	}
	dec := json.NewDecoder(buf)
	for _, wantMsg := range []string{"panic", "request"} {
		var line map[string]any
		if err := dec.Decode(&line); err != nil {
			t.Fatal(err)
		}
		if line["msg"] != wantMsg || line["request_id"] != id {
			t.Fatalf("want %s with id %s, got %v", wantMsg, id, line)
		}
		if wantMsg == "request" && line["status"] != float64(500) {
			t.Fatalf("access log status %v, want 500", line["status"])
		}
	}
}

func TestWrapAccessLogCapturesStatus(t *testing.T) {
	buf := captureLogs(t)
	h := Wrap(http.NotFoundHandler())
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/missing", nil))

	var line map[string]any
	json.Unmarshal(buf.Bytes(), &line)
	if line["status"] != float64(404) || line["path"] != "/missing" || line["method"] != "GET" {
		t.Fatalf("got %v", line)
	}
}

func TestWrapSetsRequestIDBeforeHandlerRuns(t *testing.T) {
	captureLogs(t)
	var seen string
	h := Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = RequestID(r.Context()) }))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))

	if seen == "" || seen != rec.Header().Get("X-Request-ID") {
		t.Fatalf("handler saw %q, header %q", seen, rec.Header().Get("X-Request-ID"))
	}
}

func TestWrapSkipsHealthzAccessLog(t *testing.T) {
	buf := captureLogs(t)
	h := Wrap(http.HandlerFunc(Healthz))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil))
	if buf.Len() != 0 {
		t.Fatalf("healthz logged: %s", buf.String())
	}
}
