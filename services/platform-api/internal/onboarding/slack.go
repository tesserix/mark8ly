package onboarding

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/mark8ly/platform-api/internal/outbox"
	"github.com/mark8ly/platform-api/internal/slack"
)

// NewSlackSignupHandler posts the signup notice to Slack. It reads the same
// outbox payload as the Rocket.Chat handler but leaves out the owner's name
// and email: Slack is a third party, and the admin link reaches both.
func NewSlackSignupHandler(post slack.Poster) outbox.Handler {
	return func(ctx context.Context, payload json.RawMessage) error {
		var p signupNotification
		if json.Unmarshal(payload, &p) != nil || p.TenantID == "" || p.StoreID == "" {
			return errors.New("slack: invalid signup event")
		}
		return post(ctx, "mark8ly-onboarding-"+p.TenantID, p.slackMessage())
	}
}

func (p signupNotification) slackMessage() string {
	var b strings.Builder
	b.WriteString(":tada: *New mark8ly signup*")
	for _, f := range [][2]string{
		{"Business / store", p.BusinessName}, {"Store slug", p.Slug}, {"Country", p.Country},
		{"Currency", p.Currency}, {"Classification", p.Classification},
		{"Signed up (UTC)", p.SignedUpAt.UTC().Format(time.RFC3339)}, {"Tenant ID", p.TenantID},
	} {
		if f[1] != "" && f[1] != "0001-01-01T00:00:00Z" {
			b.WriteString("\n*" + f[0] + ":* " + slack.Text(f[1]))
		}
	}
	links := []string{}
	for _, l := range [][2]string{{"Admin", p.AdminURL}, {"Storefront", p.StorefrontURL}} {
		if s := slack.Link(l[0], l[1]); s != "" {
			links = append(links, s)
		}
	}
	if len(links) > 0 {
		b.WriteString("\n" + strings.Join(links, " · "))
	}
	return b.String()
}
