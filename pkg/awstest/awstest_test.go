package awstest

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	sestypes "github.com/aws/aws-sdk-go-v2/service/ses/types"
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

func TestFlociSESRecordsVerifiedSenderAndRejectsOthers(t *testing.T) {
	f := New(t)
	f.VerifyEmail(t, "from@example.com")
	send := func(from string) error {
		_, err := f.SES.SendEmail(context.Background(), &ses.SendEmailInput{
			Source:      aws.String(from),
			Destination: &sestypes.Destination{ToAddresses: []string{"to@example.com"}},
			Message: &sestypes.Message{
				Subject: &sestypes.Content{Data: aws.String("Hi")},
				Body:    &sestypes.Body{Text: &sestypes.Content{Data: aws.String("plain")}, Html: &sestypes.Content{Data: aws.String("<b>rich</b>")}},
			},
		})
		return err
	}
	if err := send("other@example.com"); err == nil {
		t.Fatal("want an error for an unverified sender")
	}
	if err := send("from@example.com"); err != nil {
		t.Fatal(err)
	}
	got := f.SentEmails(t)
	if len(got) != 1 || got[0].From != "from@example.com" || got[0].To[0] != "to@example.com" || got[0].Subject != "Hi" || got[0].Text != "plain" || got[0].HTML != "<b>rich</b>" {
		t.Fatalf("emails = %+v", got)
	}
}
