package consumer

import (
	"context"
	"fmt"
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
type MessageHandler func(ctx context.Context, env contracts.Envelope) error

type Consumer struct {
	Workers  int
	queueURL string
	q        *sqs.Client
	handle   MessageHandler
}

// Migrate creates processed_messages in the pool's schema. Safe to run on every start.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schema)
	return err
}

func New(c *sqs.Client, pool *pgxpool.Pool, queueURL string, h Handler) *Consumer {
	fn := func(ctx context.Context, env contracts.Envelope) error {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin: %w", err)
		}
		defer tx.Rollback(ctx)

		tag, err := tx.Exec(ctx, `INSERT INTO processed_messages (message_id) VALUES ($1) ON CONFLICT DO NOTHING`, env.MessageID)
		if err != nil {
			return fmt.Errorf("dedupe: %w", err)
		}

		if tag.RowsAffected() == 0 {
			return nil
		}

		if err = h(ctx, tx, env); err != nil {
			return err
		}

		return tx.Commit(ctx)
	}
	return NewWithoutDB(c, queueURL, fn)
}

func NewWithoutDB(c *sqs.Client, queueURL string, h MessageHandler) *Consumer {
	return &Consumer{
		q:        c,
		queueURL: queueURL,
		Workers:  10,
		handle:   h,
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

	if err := c.handle(ctx, env); err != nil {
		slog.ErrorContext(ctx, "consumer handler", "err", err, "message_id", env.MessageID)
		return
	}

	if _, err := c.q.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(c.queueURL),
		ReceiptHandle: msg.ReceiptHandle,
	}); err != nil {
		slog.Error("consumer delete", "err", err)
	}
}
