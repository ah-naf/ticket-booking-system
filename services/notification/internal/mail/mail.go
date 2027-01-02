package mail

import (
	"bytes"
	"context"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"

	"ticketbooking/pkg/contracts"
)

const textBody = `Your booking is confirmed.

Event: {{.Event}}
When: {{.When}}
Seats: {{.Seats}}
Booking number: {{.BookingID}}
`

const htmlBody = `<h1>Your booking is confirmed</h1>
<p><strong>{{.Event}}</strong></p>
<ul>
<li>When: {{.When}}</li>
<li>Seats: {{.Seats}}</li>
<li>Booking number: {{.BookingID}}</li>
</ul>
`

var (
	textTmpl = texttemplate.Must(texttemplate.New("text").Parse(textBody))
	htmlTmpl = htmltemplate.Must(htmltemplate.New("html").Parse(htmlBody))
)

type Sender struct {
	client *ses.Client
	from   string
}

func New(client *ses.Client, from string) *Sender { return &Sender{client, from} }

// BookingConfirmed emails the ticket details. The HTML part escapes every value.
func (s *Sender) BookingConfirmed(ctx context.Context, to string, b contracts.BookingConfirmed) error {
	data := struct {
		Event, When, Seats string
		BookingID          int64
	}{b.EventName, b.StartsAt.UTC().Format("Mon 2 Jan 2006, 15:04 UTC"), strings.Join(b.Seats, ", "), b.BookingID}

	var text, html bytes.Buffer
	if err := textTmpl.Execute(&text, data); err != nil {
		return err
	}
	if err := htmlTmpl.Execute(&html, data); err != nil {
		return err
	}

	_, err := s.client.SendEmail(ctx, &ses.SendEmailInput{
		Source:      aws.String(s.from),
		Destination: &types.Destination{ToAddresses: []string{to}},
		Message: &types.Message{
			Subject: &types.Content{Data: aws.String("Your tickets for " + b.EventName)},
			Body: &types.Body{
				Text: &types.Content{Data: aws.String(text.String())},
				Html: &types.Content{Data: aws.String(html.String())},
			},
		},
	})
	return err
}
