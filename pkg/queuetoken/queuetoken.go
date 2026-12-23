package queuetoken

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const TTL = 10 * time.Minute

var ErrInvalid = errors.New("invalid token")
var ErrExpired = errors.New("expired token")
var ErrWrongEvent = errors.New("wrong event")

type claims struct {
	EventID   int64  `json:"event_id"`
	UserID    string `json:"user_id"`
	ExpiresAt int64  `json:"exp"`
}

var header = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256", "typ":"JWT"}`))

func sign(secret []byte, input string) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(input))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func Issue(secret []byte, eventID int64, userID string, expiresAt time.Time) string {
	payload, _ := json.Marshal(claims{
		EventID:   eventID,
		UserID:    userID,
		ExpiresAt: expiresAt.Unix(),
	})
	data := base64.RawURLEncoding.EncodeToString(payload)

	input := header + "." + data

	return input + "." + sign(secret, input)
}

func Verify(secret []byte, token string, eventID int64, now time.Time) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(secret) == 0 || parts[0] != header {
		return "", ErrInvalid
	}

	if !hmac.Equal([]byte(parts[2]), []byte(sign(secret, parts[0]+"."+parts[1]))) {
		return "", ErrInvalid
	}

	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", ErrInvalid
	}

	var c claims
	if err := json.Unmarshal(data, &c); err != nil {
		return "", ErrInvalid
	}

	if c.EventID != eventID {
		return "", ErrWrongEvent
	}

	if now.Unix() >= c.ExpiresAt {
		return "", ErrExpired
	}

	return c.UserID, nil
}
