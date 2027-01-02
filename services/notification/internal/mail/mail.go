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

type Message struct{ Subject, Text, HTML string }

type page struct {
	text *texttemplate.Template
	html *htmltemplate.Template
}

func newPage(text, html string) page {
	return page{texttemplate.Must(texttemplate.New("text").Parse(text)), htmltemplate.Must(htmltemplate.New("html").Parse(html))}
}

// render fills both parts. The HTML part escapes every value, and a link value is checked as a URL.
func (p page) render(subject string, data any) (Message, error) {
	var text, html bytes.Buffer
	if err := p.text.Execute(&text, data); err != nil {
		return Message{}, err
	}
	if err := p.html.Execute(&html, data); err != nil {
		return Message{}, err
	}
	return Message{subject, text.String(), html.String()}, nil
}

var (
	confirmedPage = newPage(`Your booking is confirmed.

Event: {{.Event}}
When: {{.When}}
Seats: {{.Seats}}
Booking number: {{.BookingID}}
`, `<h1>Your booking is confirmed</h1>
<p><strong>{{.Event}}</strong></p>
<ul>
<li>When: {{.When}}</li>
<li>Seats: {{.Seats}}</li>
<li>Booking number: {{.BookingID}}</li>
</ul>
`)

	cancelledPage = newPage(`Your booking was cancelled.

Event: {{.Event}}
Seats: {{.Seats}}
Booking number: {{.BookingID}}
Reason: {{.Reason}}
`, `<h1>Your booking was cancelled</h1>
<p><strong>{{.Event}}</strong></p>
<ul>
<li>Seats: {{.Seats}}</li>
<li>Booking number: {{.BookingID}}</li>
<li>Reason: {{.Reason}}</li>
</ul>
`)

	paymentFailedPage = newPage(`Your payment failed.

Booking number: {{.BookingID}}
Reason: {{.Reason}}

Try again: {{.RetryURL}}
`, `<h1>Your payment failed</h1>
<ul>
<li>Booking number: {{.BookingID}}</li>
<li>Reason: {{.Reason}}</li>
</ul>
<p><a href="{{.RetryURL}}">Try again</a></p>
`)
)

func BookingConfirmed(b contracts.BookingConfirmed) (Message, error) {
	return confirmedPage.render("Your tickets for "+b.EventName, struct {
		Event, When, Seats string
		BookingID          int64
	}{b.EventName, b.StartsAt.UTC().Format("Mon 2 Jan 2006, 15:04 UTC"), strings.Join(b.Seats, ", "), b.BookingID})
}

func BookingCancelled(b contracts.BookingCancelled) (Message, error) {
	return cancelledPage.render("Your booking for "+b.EventName+" was cancelled", struct {
		Event, Seats, Reason string
		BookingID            int64
	}{b.EventName, strings.Join(b.Seats, ", "), plain(b.Reason), b.BookingID})
}

// PaymentFailed links to retryURL, which the caller builds from its own configuration.
func PaymentFailed(p contracts.PaymentFailed, retryURL string) (Message, error) {
	return paymentFailedPage.render("Your payment failed", struct {
		Reason, RetryURL string
		BookingID        int64
	}{plain(p.Reason), retryURL, p.BookingID})
}

// plain turns a reason code such as payment_failed into words.
func plain(reason string) string { return strings.ReplaceAll(reason, "_", " ") }

type Sender struct {
	client *ses.Client
	from   string
}

func New(client *ses.Client, from string) *Sender { return &Sender{client, from} }

func (s *Sender) Send(ctx context.Context, to string, m Message) error {
	_, err := s.client.SendEmail(ctx, &ses.SendEmailInput{
		Source:      aws.String(s.from),
		Destination: &types.Destination{ToAddresses: []string{to}},
		Message: &types.Message{
			Subject: &types.Content{Data: aws.String(m.Subject)},
			Body: &types.Body{
				Text: &types.Content{Data: aws.String(m.Text)},
				Html: &types.Content{Data: aws.String(m.HTML)},
			},
		},
	})
	return err
}
