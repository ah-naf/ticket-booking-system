package awstest

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sns/types"
)

func TestFlociDelivers(t *testing.T) {
	f := New(t)
	for _, name := range []string{"std-topic", "fifo-topic.fifo"} {
		arn := f.Topic(t, name)
		qname := "q-" + name
		url := f.Queue(t, qname, arn)
		e := types.PublishBatchRequestEntry{Id: aws.String("1"), Message: aws.String(`{"hi":"` + name + `"}`)}
		if name == "fifo-topic.fifo" {
			e.MessageGroupId, e.MessageDeduplicationId = aws.String("g"), aws.String("d1")
		}
		if _, err := f.SNS.PublishBatch(context.Background(), &sns.PublishBatchInput{TopicArn: aws.String(arn), PublishBatchRequestEntries: []types.PublishBatchRequestEntry{e}}); err != nil {
			t.Fatal(err)
		}
		got := f.Receive(t, url, 10*time.Second)
		if len(got) != 1 || got[0] != `{"hi":"`+name+`"}` {
			t.Fatalf("%s: got %v", name, got)
		}
	}
}
