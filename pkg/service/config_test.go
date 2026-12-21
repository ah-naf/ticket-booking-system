package service

import (
	"strings"
	"testing"
	"time"
)

func TestEnv(t *testing.T) {
	t.Setenv("TEST_DB", "postgres://x")
	t.Setenv("TEST_PORT", "9000")
	e := &Env{}
	db, port := e.Required("TEST_DB"), e.Int("TEST_PORT", 8080)
	timeout, name := e.Duration("TEST_TIMEOUT", 5*time.Second), e.Str("TEST_NAME", "svc")
	if err := e.Err(); err != nil {
		t.Fatal(err)
	}
	if db != "postgres://x" || port != 9000 || timeout != 5*time.Second || name != "svc" {
		t.Fatalf("got %q %d %v %q", db, port, timeout, name)
	}
}

func TestEnvReportsAllErrors(t *testing.T) {
	t.Setenv("TEST_DB", "")
	t.Setenv("TEST_PORT", "abc")
	t.Setenv("TEST_TIMEOUT", "xyz")
	e := &Env{}
	e.Required("TEST_DB")
	e.Int("TEST_PORT", 1)
	e.Duration("TEST_TIMEOUT", time.Second)
	err := e.Err()
	for _, name := range []string{"TEST_DB", "TEST_PORT", "TEST_TIMEOUT"} {
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("error %v missing %s", err, name)
		}
	}
}
