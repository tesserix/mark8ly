package email

import (
	"context"
	"fmt"
	"sort"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

// ProviderSES is selected by EMAIL_PRIMARY_PROVIDER=ses (AWS). It needs no
// API key: the caller's IAM role sends.
const ProviderSES = "ses"

// SESAPI is the one SESv2 call SESSender makes.
type SESAPI interface {
	SendEmail(ctx context.Context, in *sesv2.SendEmailInput, optFns ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

type SESSender struct{ client SESAPI }

func NewSESSender(client SESAPI) *SESSender { return &SESSender{client: client} }

func (s *SESSender) Name() string { return ProviderSES }

func (s *SESSender) Send(ctx context.Context, msg Message) error {
	if err := validate(msg); err != nil {
		return err
	}
	_, err := s.client.SendEmail(ctx, buildSESInput(msg))
	if err != nil {
		return fmt.Errorf("email: ses SendEmail: %w", err)
	}
	return nil
}

func buildSESInput(msg Message) *sesv2.SendEmailInput {
	from := msg.From
	if msg.FromName != "" {
		from = fmt.Sprintf("%s <%s>", msg.FromName, msg.From)
	}
	body := &types.Body{}
	if msg.HTMLBody != "" {
		body.Html = &types.Content{Data: aws.String(msg.HTMLBody), Charset: aws.String("UTF-8")}
	}
	if msg.TextBody != "" {
		body.Text = &types.Content{Data: aws.String(msg.TextBody), Charset: aws.String("UTF-8")}
	}
	m := &types.Message{
		Subject: &types.Content{Data: aws.String(msg.Subject), Charset: aws.String("UTF-8")},
		Body:    body,
	}
	for k, v := range msg.Headers {
		m.Headers = append(m.Headers, types.MessageHeader{Name: aws.String(k), Value: aws.String(v)})
	}
	for _, a := range msg.Attachments {
		att := types.Attachment{
			FileName:           aws.String(a.Filename),
			RawContent:         a.Content,
			ContentDisposition: types.AttachmentContentDispositionAttachment,
			// Without this SES treats the bytes as text: binary bytes became
			// U+FFFD and newlines CRLF, so PDFs arrived blank.
			ContentTransferEncoding: types.AttachmentContentTransferEncodingBase64,
		}
		if a.ContentType != "" {
			att.ContentType = aws.String(a.ContentType)
		}
		m.Attachments = append(m.Attachments, att)
	}

	// Attribution as on the other providers; SES tag rules match Resend's,
	// so unsafe ones are skipped rather than failing the send.
	keys := make([]string, 0, len(msg.CustomArgs))
	for k := range msg.CustomArgs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var tags []types.MessageTag
	for _, k := range keys {
		if v := msg.CustomArgs[k]; resendTagSafe(k) && resendTagSafe(v) {
			tags = append(tags, types.MessageTag{Name: aws.String(k), Value: aws.String(v)})
		}
	}

	in := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(from),
		Destination:      &types.Destination{ToAddresses: []string{msg.To}},
		Content:          &types.EmailContent{Simple: m},
		EmailTags:        tags,
	}
	if msg.ReplyTo != "" {
		in.ReplyToAddresses = []string{msg.ReplyTo}
	}
	if msg.ConfigurationSet != "" {
		in.ConfigurationSetName = aws.String(msg.ConfigurationSet)
	}
	return in
}
