package service

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Env reads environment variables and collects every error, so a service reports all bad config at once.
type Env struct{ errs []error }

func (e *Env) Required(name string) string {
	v := os.Getenv(name)
	if v == "" {
		e.errs = append(e.errs, fmt.Errorf("missing required environment variable %s", name))
	}
	return v
}

func (e *Env) Str(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func (e *Env) Int(name string, def int) int {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("invalid %s=%q: %w", name, v, err))
	}
	return n
}

func (e *Env) Duration(name string, def time.Duration) time.Duration {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("invalid %s=%q: %w", name, v, err))
	}
	return d
}

func (e *Env) Err() error { return errors.Join(e.errs...) }
