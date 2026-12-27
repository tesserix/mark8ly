package aisetup

import (
	"context"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/marketplace-api/internal/platform/slack"
)

// SlackAlerts posts a stuck or partly failed AI run to the support channel; no seller content.
type SlackAlerts struct {
	Post  slack.Poster
	Stage string
}

func (a SlackAlerts) Alert(ctx context.Context, r assistedonboarding.Request, problem string) {
	if a.Post == nil {
		return
	}
	text := ":robot_face: *AI setup needs a look*\n*Environment:* " + slack.Text(a.Stage) +
		"\n*Store ID:* " + r.StoreID + "\n*Request ID:* " + r.ID + "\n*Status:* " + r.Status + "\n*Problem:* " + slack.Text(problem)
	_ = a.Post(ctx, "mark8ly-aisetup-"+r.ID+"-"+r.Status, text)
}
