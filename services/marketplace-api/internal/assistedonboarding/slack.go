package assistedonboarding

import (
	"context"
	"strconv"
	"strings"

	"github.com/mark8ly/marketplace-api/internal/platform/slack"
)

// NewSlackNotifier posts the request notice; it leaves owner contact details out.
func NewSlackNotifier(post slack.Poster, stage string) Notifier {
	return slackNotifier{post: post, stage: stage}
}

type slackNotifier struct {
	post  slack.Poster
	stage string
}

func (n slackNotifier) Notify(ctx context.Context, v Notice) error {
	var b strings.Builder
	b.WriteString(":handshake: *Onboarding assistance requested*")
	for _, f := range [][2]string{
		{"Environment", n.stage}, {"Store ID", v.StoreID}, {"Store", v.StoreName}, {"Slug", v.StoreSlug}, {"Country", v.CountryCode},
		{"Data files", strconv.Itoa(v.DataFiles)}, {"Images", strconv.Itoa(v.ImageFiles)},
		{"Request ID", v.RequestID}, {"Tenant ID", v.TenantID},
	} {
		if f[1] != "" {
			b.WriteString("\n*" + f[0] + ":* " + slack.Text(f[1]))
		}
	}
	b.WriteString("\n*Access:* Merchant consent recorded. Only pre-sales and support may download files while the request is open. Access ends at completion.")
	b.WriteString("\n*Retention:* Kept for 30 days after completion, archived for 30 more days, then deleted. Payments and shipping stay with the merchant.")
	if n.stage == "development" {
		b.WriteString("\n<https://console.tesserix.app/mark8ly/onboarding-assistance/" + v.RequestID + "?environment=development|Review development request>")
	} else if n.stage == "production" {
		b.WriteString("\n<https://console.tesserix.app/mark8ly/onboarding-assistance/" + v.RequestID + "|Review request and merchant instructions>")
	}
	return n.post(ctx, "mark8ly-assist-"+v.TenantID+"-"+v.RequestID, b.String())
}
