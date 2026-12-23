package queuetoken

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestVerify(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	token := Issue(secret, 7, "alice", now.Add(TTL))

	if user, err := Verify(secret, token, 7, now); err != nil || user != "alice" {
		t.Fatalf("valid: %q, %v", user, err)
	}

	parts := strings.Split(token, ".")
	other := strings.Split(Issue(secret, 7, "mallory", now.Add(TTL)), ".")
	enc := base64.RawURLEncoding.EncodeToString

	for name, c := range map[string]struct {
		secret []byte
		token  string
		event  int64
		now    time.Time
		want   error
	}{
		"expired":      {secret, token, 7, now.Add(TTL), ErrExpired},
		"wrong secret": {[]byte("another secret"), token, 7, now, ErrInvalid},
		"empty secret": {nil, token, 7, now, ErrInvalid},
		"wrong event":  {secret, token, 8, now, ErrWrongEvent},
		"swapped body": {secret, parts[0] + "." + other[1] + "." + parts[2], 7, now, ErrInvalid},
		"alg none":     {secret, enc([]byte(`{"alg":"none"}`)) + "." + parts[1] + ".", 7, now, ErrInvalid},
		"garbage":      {secret, "abc", 7, now, ErrInvalid},
	} {
		if _, err := Verify(c.secret, c.token, c.event, c.now); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}
