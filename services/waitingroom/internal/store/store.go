package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"ticketbooking/pkg/queuetoken"
	"ticketbooking/pkg/redis"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type Store struct {
	rdb *redis.Client
}

const admitScript = `
	-- KEYS[1]: queue of one event, queue:{event_id}
	-- KEYS[2]: set of events that have a queue
	-- ARGV[1]: number of users to admit
	-- ARGV[2]: admission TTL in seconds
	-- ARGV[3]: admission key prefix, admitted:{event_id}:
	-- ARGV[4]: event id
	-- Returns {admitted count, users left in queue}.
	-- shortcut: builds admitted:* keys inside the script, so it does not work on Redis Cluster.
	
	local popped = redis.call("ZPOPMIN", KEYS[1], ARGV[1])
	for i = 1, #popped, 2 do
		redis.call("SET", ARGV[3] .. popped[i], 1, "EX", ARGV[2])
	end
	local left = redis.call("ZCARD", KEYS[1])
	if left == 0 then
		redis.call("SREM", KEYS[2], ARGV[4])
	end
	return {#popped / 2, left}
`

func New(r *redis.Client) *Store {
	r.Register("admit", admitScript)
	return &Store{rdb: r}
}

func (s *Store) Join(ctx context.Context, eventID int64, userID string) (int64, error) {
	key := fmt.Sprintf("queue:%v", eventID)
	currentTime := float64(time.Now().UnixMicro())

	pipeline := s.rdb.TxPipeline()
	pipeline.ZAddNX(ctx, key, goredis.Z{Member: userID, Score: currentTime})
	cmd := pipeline.ZRank(ctx, key, userID)
	pipeline.SAdd(ctx, "waitingroom:events", eventID)
	_, err := pipeline.Exec(ctx)
	if err != nil {
		return 0, err
	}

	return cmd.Val() + 1, nil
}

func (s *Store) Position(ctx context.Context, eventID int64, userID string) (position int64, found bool, err error) {
	key := fmt.Sprintf("queue:%v", eventID)
	rankCmd := s.rdb.ZRank(ctx, key, userID)
	if err := rankCmd.Err(); err != nil {
		if errors.Is(err, goredis.Nil) {
			return 0, false, nil
		}
		return 0, false, err
	}

	return rankCmd.Val() + 1, true, nil
}

func (s *Store) Events(ctx context.Context) ([]int64, error) {
	ids, err := s.rdb.SMembers(ctx, "waitingroom:events").Result()
	if err != nil {
		return nil, err
	}

	var events []int64
	for _, e := range ids {
		var eventID int64
		if _, err := fmt.Sscan(e, &eventID); err != nil {
			return nil, err
		}
		events = append(events, eventID)
	}
	return events, nil
}

func (s *Store) Admit(ctx context.Context, eventID, n int64) (int64, int64, error) {
	res, err := s.rdb.Run(ctx, "admit", []string{
		fmt.Sprintf("queue:%d", eventID),
		"waitingroom:events",
	}, n, int(queuetoken.TTL.Seconds()), fmt.Sprintf("admitted:%d:", eventID), eventID)
	if err != nil {
		return 0, 0, err
	}

	arr, ok := res.([]any)
	if !ok || len(arr) != 2 {
		return 0, 0, fmt.Errorf("unexpected result: %v", res)
	}

	admitted, ok1 := arr[0].(int64)
	left, ok2 := arr[1].(int64)
	if !ok1 || !ok2 {
		return 0, 0, fmt.Errorf("unexpected result types: %v", arr)
	}

	return admitted, left, nil
}

func (s *Store) Admitted(ctx context.Context, eventID int64, userID string) (ttl time.Duration, admitted bool, err error) {
	ttl, err = s.rdb.PTTL(ctx, fmt.Sprintf("admitted:%d:%v", eventID, userID)).Result()
	if err != nil {
		return ttl, false, err
	}
	return ttl, ttl > 0, nil
}

func (s *Store) Enable(ctx context.Context, eventID int64, ratePerMinute int) error {
	return s.rdb.HSet(ctx, "waitingroom:config", strconv.FormatInt(eventID, 10), ratePerMinute).Err()
}

func (s *Store) Disable(ctx context.Context, eventID int64) error {
	return s.rdb.HDel(ctx, "waitingroom:config", strconv.FormatInt(eventID, 10)).Err()
}

func (s *Store) Enabled(ctx context.Context, eventID int64) (bool, error) {
	return s.rdb.HExists(ctx, "waitingroom:config", strconv.FormatInt(eventID, 10)).Result()
}

func (s *Store) Rates(ctx context.Context) (map[int64]int, error) {
	raw, err := s.rdb.HGetAll(ctx, "waitingroom:config").Result()
	if err != nil {
		return nil, err
	}

	result := make(map[int64]int)
	for k, v := range raw {
		newKey, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			return nil, err
		}

		newVal, err := strconv.Atoi(v)
		if err != nil {
			return nil, err
		}

		result[newKey] = newVal
	}
	return result, nil
}
