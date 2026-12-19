package assistedonboarding

import (
	"context"
	"strconv"
	"strings"

	"github.com/mark8ly/marketplace-api/internal/platform/slack"
)

// NewSlackNotifier posts the request notice; it leaves owner contact details out.
func NewSlackNotifier(post slack.Poster) Notifier { return slackNotifier{post: post} }

type slackNotifier struct{ post slack.Poster }

func (n slackNotifier) Notify(ctx context.Context, v Notice) error {
	var b strings.Builder
	b.WriteString(":handshake: *Onboarding assistance requested*")
	for _, f := range [][2]string{
		{"Store", v.StoreName}, {"Slug", v.StoreSlug}, {"Country", v.CountryCode},
		{"Data files", strconv.Itoa(v.DataFiles)}, {"Images", strconv.Itoa(v.ImageFiles)},
		{"Request ID", v.RequestID}, {"Tenant ID", v.TenantID},
	} {
		if f[1] != "" {
			b.WriteString("\n*" + f[0] + ":* " + slack.Text(f[1]))
		}
	}
	if v.Note != "" {
		b.WriteString("\n*Note:* " + slack.Text(v.Note))
	}
	b.WriteString("\n*Consent:* merchant confirmed staff may download these files")
	b.WriteString("\nOpen the console: Mark8ly → Onboarding assistance")
	return n.post(ctx, "mark8ly-assist-"+v.RequestID, b.String())
}
