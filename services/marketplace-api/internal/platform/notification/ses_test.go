package notification

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

type fakeSES struct {
	got *sesv2.SendEmailInput
	err error
}

func (f *fakeSES) SendEmail(_ context.Context, in *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	f.got = in
	return &sesv2.SendEmailOutput{}, f.err
}

func TestSESSenderSend(t *testing.T) {
	fake := &fakeSES{}
	msg := Email{
		To: "seller@example.com", From: "Mark8ly <noreply@dev.mark8ly.com>",
		Subject: "Your code", HTMLBody: "<p>123456</p>", TextBody: "123456", TenantID: "t-1",
	}
	if err := NewSESSender(fake).Send(context.Background(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
	in := fake.got
	if got := *in.FromEmailAddress; got != msg.From {
		t.Errorf("from = %q", got)
	}
	if len(in.Destination.ToAddresses) != 1 || in.Destination.ToAddresses[0] != msg.To {
		t.Errorf("to = %v", in.Destination.ToAddresses)
	}
	s := in.Content.Simple
	if *s.Subject.Data != msg.Subject || *s.Body.Html.Data != msg.HTMLBody || *s.Body.Text.Data != msg.TextBody {
		t.Errorf("content = %+v", s)
	}
	tags := map[string]string{}
	for _, tg := range in.EmailTags {
		tags[*tg.Name] = *tg.Value
	}
	if tags["product"] != "mark8ly" || tags["tenant_id"] != "t-1" {
		t.Errorf("tags = %v", tags)
	}
}

func TestSESSenderOmitsEmptyBody(t *testing.T) {
	fake := &fakeSES{}
	if err := NewSESSender(fake).Send(context.Background(), Email{To: "a@b.c", From: "x@y.z", Subject: "s", TextBody: "t"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if fake.got.Content.Simple.Body.Html != nil {
		t.Error("an empty HTML body must not be sent as an empty part")
	}
	for _, tg := range fake.got.EmailTags {
		if *tg.Name == "tenant_id" {
			t.Error("no tenant_id tag without a tenant")
		}
	}
}

func TestSESSenderErrors(t *testing.T) {
	if err := NewSESSender(&fakeSES{}).Send(context.Background(), Email{Subject: "s", TextBody: "t"}); !errors.Is(err, ErrNoRecipient) {
		t.Errorf("no recipient: %v", err)
	}
	boom := errors.New("MessageRejected")
	if err := NewSESSender(&fakeSES{err: boom}).Send(context.Background(), Email{To: "a@b.c", Subject: "s", TextBody: "t"}); !errors.Is(err, boom) {
		t.Errorf("provider error not wrapped: %v", err)
	}
}
