package db

import (
	"context"
	"testing"
	"time"
)

func TestOpenRejectsBadURL(t *testing.T) {
	if _, err := Open(context.Background(), "not a url", "x"); err == nil {
		t.Fatal("want error")
	}
}

func TestOpenFailsWhenDatabaseDown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := Open(ctx, "postgres://u:p@127.0.0.1:1/db", "x"); err == nil {
		t.Fatal("want ping error")
	}
}
