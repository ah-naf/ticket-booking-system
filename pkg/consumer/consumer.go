package consumer

import (
	"context"
	"log/slog"
	"sync"
	"ticketbooking/pkg/contracts"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `
CREATE TABLE IF NOT EXISTS processed_messages (
	message_id uuid PRIMARY KEY,
	processed_at timestamptz NOT NULL DEFAULT now()
);`

type Handler func(ctx context.Context, tx pgx.Tx, env contracts.Envelope) error

type Consumer struct {
	Workers  int
	pool     *pgxpool.Pool
	queueURL string
	q        *sqs.Client
	handler  Handler
}

// Migrate creates processed_messages in the pool's schema. Safe to run on every start.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schema)
	return err
}

func New(c *sqs.Client, pool *pgxpool.Pool, queueURL string, h Handler) *Consumer {
	return &Consumer{
		q: c, handler: h, queueURL: queueURL, pool: pool, Workers: 10,
	}
}

func (c *Consumer) Run(ctx context.Context) {
	if c.Workers <= 0 {
		c.Workers = 10
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, c.Workers)
	defer wg.Wait()

	for ctx.Err() == nil {
		out, err := c.q.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(c.queueURL),
			MaxNumberOfMessages: 10,
			WaitTimeSeconds:     20,
		})

		if err != nil {
			if ctx.Err() != nil {
				return
			}

			slog.Error("receive message", "err", err)
			time.Sleep(time.Second)
			continue
		}

		for _, msg := range out.Messages {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}

			wg.Add(1)

			go func(m types.Message) {
				defer wg.Done()
				defer func() { <-sem }()

				c.processMessage(context.WithoutCancel(ctx), m)
			}(msg)
		}
	}
}

func (c *Consumer) processMessage(ctx context.Context, msg types.Message) {
	env, err := contracts.DecodeEnvelope([]byte(aws.ToString(msg.Body)))
	if err != nil {
		slog.Error("consumer decode", "err", err)
		return
	}

	tx, err := c.pool.Begin(ctx)
	if err != nil {
		slog.Error("consumer begin", "err", err)
		return
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `INSERT INTO processed_messages (message_id) VALUES ($1) ON CONFLICT DO NOTHING`, env.MessageID)
	if err != nil {
		slog.Error("consumer dedupe", "err", err)
		return
	}

	if tag.RowsAffected() == 1 {
		if err := c.handler(ctx, tx, env); err != nil {
			slog.Error("consumer handler", "err", err, "message_id", env.MessageID)
			return
		}
		if err := tx.Commit(ctx); err != nil {
			slog.Error("consumer commit", "err", err)
			return
		}
	}

	if _, err := c.q.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(c.queueURL),
		ReceiptHandle: msg.ReceiptHandle,
	}); err != nil {
		slog.Error("consumer delete", "err", err)
	}
}
