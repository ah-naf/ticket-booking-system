package outbox

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"ticketbooking/pkg/contracts"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sns/types"
)

type SNS struct {
	client *sns.Client
	arns   map[string]string
}

func NewSNS(client *sns.Client, arns map[string]string) *SNS {
	return &SNS{
		client: client,
		arns:   arns,
	}
}

func (p *SNS) Publish(ctx context.Context, rows []Row) ([]int64, error) {
	var sent []int64
	var errs []error
	for _, topic := range topicsInOrder(rows) {
		group := rowsOf(rows, topic)
		arn, ok := p.arns[topic]
		if !ok {
			errs = append(errs, fmt.Errorf("outbox: no ARN for topic %q", topic))
			continue
		}

		for _, chunk := range chunks(group, batchSize, contracts.MaxMessageSize) {
			ids, err := p.publishChunk(ctx, arn, chunk)
			sent = append(sent, ids...)
			if err != nil {
				errs = append(errs, err)
			}
		}
	}
	return sent, errors.Join(errs...)
}

func (p *SNS) publishChunk(ctx context.Context, arn string, rows []Row) ([]int64, error) {
	fifo := strings.HasSuffix(arn, ".fifo")
	entries := make([]types.PublishBatchRequestEntry, len(rows))

	for i, r := range rows {
		e := types.PublishBatchRequestEntry{Id: aws.String(strconv.FormatInt(r.ID, 10)), Message: aws.String(string(r.Payload))}
		if fifo {
			env, err := contracts.DecodeEnvelope(r.Payload)
			if err != nil {
				return nil, err
			}
			e.MessageGroupId, e.MessageDeduplicationId = aws.String(r.Key), aws.String(env.MessageID)
		}
		entries[i] = e
	}

	out, err := p.client.PublishBatch(ctx, &sns.PublishBatchInput{TopicArn: aws.String(arn), PublishBatchRequestEntries: entries})
	if err != nil {
		return nil, err
	}

	var sent []int64
	for _, s := range out.Successful {
		id, _ := strconv.ParseInt(aws.ToString(s.Id), 10, 64)
		sent = append(sent, id)
	}
	var errs []error
	for _, f := range out.Failed {
		errs = append(errs, fmt.Errorf("outbox: row %s: %s", aws.ToString(f.Id), aws.ToString(f.Message)))
	}
	return sent, errors.Join(errs...)
}

func topicsInOrder(rows []Row) []string {
	var topics []string
	seen := map[string]bool{}
	for _, r := range rows {
		if !seen[r.Topic] {
			seen[r.Topic] = true
			topics = append(topics, r.Topic)
		}
	}
	return topics
}

func rowsOf(rows []Row, topic string) []Row {
	var out []Row
	for _, r := range rows {
		if r.Topic == topic {
			out = append(out, r)
		}
	}
	return out
}

func chunks(rows []Row, maxCount, maxBytes int) [][]Row {
	var out [][]Row
	var cur []Row
	size := 0

	for _, r := range rows {
		if len(cur) > 0 && (len(cur) == maxCount || size+len(r.Payload) > maxBytes) {
			out = append(out, cur)
			cur, size = nil, 0
		}
		cur = append(cur, r)
		size += len(r.Payload)
	}

	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}
