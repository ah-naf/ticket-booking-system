package store

import (
	"context"
	"errors"
	"fmt"
	"ticketbooking/pkg/redis"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type Store struct {
	rdb *redis.Client
}

func New(r *redis.Client) *Store {
	return &Store{rdb: r}
}

func (s *Store) Join(ctx context.Context, eventID int64, userID string) (int64, error) {
	key := fmt.Sprintf("queue:%v", eventID)
	currentTime := float64(time.Now().UnixMicro())

	pipeline := s.rdb.TxPipeline()
	pipeline.ZAddNX(ctx, key, goredis.Z{Member: userID, Score: currentTime})
	cmd := pipeline.ZRank(ctx, key, userID)
	_, err := pipeline.Exec(ctx)
	if err != nil {
		return 0, err
	}

	return cmd.Val() + 1, nil
}

func (s *Store) Position(ctx context.Context, eventID int64, userID string) (int64, bool, error) {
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
