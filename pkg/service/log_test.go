package service

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

func TestLoggerAddsRequestID(t *testing.T) {
	var buf bytes.Buffer
	log := NewLogger(&buf).With("svc", "event")
	log.InfoContext(WithRequestID(context.Background(), "abc"), "hello")

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line["request_id"] != "abc" || line["msg"] != "hello" || line["svc"] != "event" {
		t.Fatalf("got %v", line)
	}
}

func TestLoggerWithoutRequestID(t *testing.T) {
	var buf bytes.Buffer
	NewLogger(&buf).Info("hello")
	if bytes.Contains(buf.Bytes(), []byte("request_id")) {
		t.Fatalf("unexpected request_id: %s", buf.String())
	}
}
