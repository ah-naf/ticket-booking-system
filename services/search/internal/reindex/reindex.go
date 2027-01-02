package reindex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ticketbooking/services/search/internal/store"
)

type Config struct {
	OpenSearchURL, EventURL string
	Grace                   time.Duration
}

type Counts struct{ Read, Indexed, Errors int }

var client = &http.Client{Timeout: 30 * time.Second}

func Run(ctx context.Context, c Config) (counts Counts, err error) {
	if c.OpenSearchURL == "" || c.EventURL == "" {
		return counts, errors.New("opensearch and event service URLs are required")
	}

	s := store.New(c.OpenSearchURL)
	old, err := s.AliasIndex(ctx)
	if err != nil {
		return counts, err
	}
	n, ok := strings.CutPrefix(old, "events_v")
	version, convErr := strconv.Atoi(n)
	if !ok || convErr != nil {
		return counts, fmt.Errorf("unexpected index name %q", old)
	}
	target := fmt.Sprintf("events_v%d", version+1)

	if err := s.DeleteIndex(ctx, target); err != nil {
		return counts, err
	}
	if err := s.CreateIndex(ctx, target); err != nil {
		return counts, err
	}

	swapped := false
	defer func() {
		if err != nil && !swapped {
			cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			s.DeleteIndex(cleanup, target)
		}
	}()

	for after := int64(0); ; {
		items, next, err := fetch(ctx, c.EventURL, after)
		if err != nil {
			return counts, err
		}
		failed, err := s.BulkIndex(ctx, target, items)
		if err != nil {
			return counts, err
		}
		counts.Read += len(items)
		counts.Indexed += len(items) - failed
		counts.Errors += failed

		if next == nil {
			break
		}
		if *next <= after {
			return counts, errors.New("event list cursor did not advance")
		}
		after = *next
	}

	if counts.Errors > 0 {
		return counts, fmt.Errorf("%d documents rejected, alias not moved", counts.Errors)
	}
	if err := s.Refresh(ctx, target); err != nil {
		return counts, err
	}
	// ponytail: a swap that times out but was applied is cleaned up as a failure, so re-check AliasIndex if that ever happens
	if err := s.SwapAlias(ctx, old, target); err != nil {
		return counts, err
	}
	swapped = true

	select {
	case <-time.After(c.Grace):
	case <-ctx.Done():
		return counts, ctx.Err()
	}
	return counts, s.DeleteIndex(ctx, old)
}

func fetch(ctx context.Context, base string, after int64) (items []store.Item, next *int64, err error) {
	url := base + "/internal/events?after_id=" + strconv.FormatInt(after, 10) + "&limit=100"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("event list: status %d", resp.StatusCode)
	}

	var page struct {
		Events      []store.Item `json:"events"`
		NextAfterID *int64       `json:"next_after_id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&page); err != nil {
		return nil, nil, fmt.Errorf("event list: decode: %w", err)
	}
	return page.Events, page.NextAfterID, nil
}
