package notification

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

// ProviderSES is selected by EMAIL_PROVIDER=ses (AWS). It needs no API key:
// the caller's IAM role sends. Bounces and complaints are routed by the
// identity's default configuration set, so messages name none.
const ProviderSES = "ses"

// SESAPI is the one SESv2 call SESSender makes.
type SESAPI interface {
	SendEmail(ctx context.Context, in *sesv2.SendEmailInput, optFns ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

// SESSender sends emails through Amazon SES (v2 API).
type SESSender struct{ client SESAPI }

// NewSESSender wraps an SESv2 client (sesv2.NewFromConfig).
func NewSESSender(client SESAPI) *SESSender { return &SESSender{client: client} }

// Send dispatches a single Email via SES.
func (s *SESSender) Send(ctx context.Context, msg Email) error {
	if err := validate(msg); err != nil {
		return err
	}
	body := &types.Body{}
	if msg.HTMLBody != "" {
		body.Html = &types.Content{Data: aws.String(msg.HTMLBody), Charset: aws.String("UTF-8")}
	}
	if msg.TextBody != "" {
		body.Text = &types.Content{Data: aws.String(msg.TextBody), Charset: aws.String("UTF-8")}
	}
	// Same attribution as the Resend tags; tenant ids are UUIDs, which SES tag values accept.
	tags := []types.MessageTag{{Name: aws.String("product"), Value: aws.String("mark8ly")}}
	if msg.TenantID != "" {
		tags = append(tags, types.MessageTag{Name: aws.String("tenant_id"), Value: aws.String(msg.TenantID)})
	}
	_, err := s.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(msg.From),
		Destination:      &types.Destination{ToAddresses: []string{msg.To}},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject: &types.Content{Data: aws.String(msg.Subject), Charset: aws.String("UTF-8")},
			Body:    body,
		}},
		EmailTags: tags,
	})
	if err != nil {
		return fmt.Errorf("notification: ses SendEmail: %w", err)
	}
	return nil
}

// Name identifies the provider in logs.
func (s *SESSender) Name() string { return ProviderSES }
