package email

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

type fakeSES struct {
	in  *sesv2.SendEmailInput
	err error
}

func (f *fakeSES) SendEmail(_ context.Context, in *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	f.in = in
	return &sesv2.SendEmailOutput{}, f.err
}

func TestSESSenderBuildsTheFullMessage(t *testing.T) {
	f := &fakeSES{}
	err := NewSESSender(f).Send(context.Background(), Message{
		From: "billing@dev.mark8ly.com", FromName: "Mark8ly", To: "a@example.com", ReplyTo: "help@mark8ly.com",
		Subject: "Invoice", HTMLBody: "<p>hi</p>", TextBody: "hi",
		CustomArgs:  map[string]string{"kind": "invoice", "bad key": "x"},
		Attachments: []Attachment{{Filename: "invoice.pdf", ContentType: "application/pdf", Content: []byte("%PDF")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := f.in
	if aws.ToString(in.FromEmailAddress) != "Mark8ly <billing@dev.mark8ly.com>" || in.Destination.ToAddresses[0] != "a@example.com" {
		t.Fatalf("envelope: %+v", in)
	}
	if len(in.ReplyToAddresses) != 1 || in.ReplyToAddresses[0] != "help@mark8ly.com" {
		t.Fatalf("reply-to: %v", in.ReplyToAddresses)
	}
	m := in.Content.Simple
	if aws.ToString(m.Body.Html.Data) != "<p>hi</p>" || aws.ToString(m.Body.Text.Data) != "hi" {
		t.Fatal("bodies not carried")
	}
	if len(m.Attachments) != 1 || aws.ToString(m.Attachments[0].FileName) != "invoice.pdf" || string(m.Attachments[0].RawContent) != "%PDF" {
		t.Fatalf("attachment: %+v", m.Attachments)
	}
	if m.Attachments[0].ContentTransferEncoding != types.AttachmentContentTransferEncodingBase64 {
		t.Fatalf("binary attachments must be sent base64, got %q", m.Attachments[0].ContentTransferEncoding)
	}
	if len(in.EmailTags) != 1 || aws.ToString(in.EmailTags[0].Name) != "kind" {
		t.Fatalf("tags: %+v", in.EmailTags)
	}
	if in.ConfigurationSetName != nil {
		t.Fatalf("no configuration set asked for, got %q", aws.ToString(in.ConfigurationSetName))
	}
}

func TestSESSenderSetsTheConfigurationSet(t *testing.T) {
	f := &fakeSES{}
	err := NewSESSender(f).Send(context.Background(), Message{
		From: "shop@news-dev.getmark8ly.com", To: "a@example.com", Subject: "Sale", TextBody: "hi",
		ConfigurationSet: "campaign-set",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := aws.ToString(f.in.ConfigurationSetName); got != "campaign-set" {
		t.Fatalf("configuration set = %q, want campaign-set", got)
	}
}

func TestSESSenderRejectsInvalidAndReportsFailure(t *testing.T) {
	f := &fakeSES{}
	if err := NewSESSender(f).Send(context.Background(), Message{To: "a@example.com", Subject: "x", TextBody: "x"}); err == nil || f.in != nil {
		t.Fatal("a message with no From must fail before calling SES")
	}
	f.err = errors.New("throttled")
	if err := NewSESSender(f).Send(context.Background(), Message{From: "a@b.c", To: "d@e.f", Subject: "x", TextBody: "x"}); err == nil {
		t.Fatal("SES error must surface")
	}
}
