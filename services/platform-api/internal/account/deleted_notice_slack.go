package account

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/mark8ly/platform-api/internal/outbox"
	"github.com/mark8ly/platform-api/internal/slack"
)

// NewSlackTenantDeletedNoticeHandler posts the store-deleted notice to Slack.
// It reads the same payload as the Rocket.Chat handler but leaves out the
// owner's email and the merchant's free-text reason: Slack is a third party.
// The reason code is kept, since it is a fixed label.
func NewSlackTenantDeletedNoticeHandler(post slack.Poster) outbox.Handler {
	return func(ctx context.Context, payload json.RawMessage) error {
		var n deletedNotice
		if json.Unmarshal(payload, &n) != nil || n.TenantID == "" {
			return errors.New("slack: invalid tenant deleted event")
		}
		return post(ctx, "mark8ly-deleted-"+n.TenantID, n.slackMessage())
	}
}

func (n deletedNotice) slackMessage() string {
	var b strings.Builder
	b.WriteString(":wave: *mark8ly store deleted*")
	days := ""
	if !n.SignedUpAt.IsZero() {
		days = strconv.Itoa(int(n.DeletedAt.Sub(n.SignedUpAt).Hours() / 24))
	}
	reason := "not given"
	if label := exitReasonLabels[n.Reason]; label != "" {
		reason = label
	}
	for _, f := range [][2]string{
		{"Business", n.Name}, {"Store slug", strings.Join(n.StoreSlugs, ", ")}, {"Days active", days},
		{"Reason", reason}, {"Deleted (UTC)", utc(n.DeletedAt)}, {"Tenant ID", n.TenantID},
	} {
		if f[1] != "" {
			b.WriteString("\n*" + f[0] + ":* " + slack.Text(f[1]))
		}
	}
	if n.Counts == nil {
		b.WriteString("\n_Activity counts unavailable._")
		return b.String()
	}
	yes := func(table string) string {
		if n.Counts[table] > 0 {
			return "yes"
		}
		return "no"
	}
	b.WriteString("\n*Products:* " + strconv.FormatInt(n.Counts["products"], 10) +
		" · *Orders:* " + strconv.FormatInt(n.Counts["orders"], 10) +
		" · *Payments connected:* " + yes("payment_gateway_configs") +
		" · *Custom domain:* " + yes("custom_domains"))
	return b.String()
}
