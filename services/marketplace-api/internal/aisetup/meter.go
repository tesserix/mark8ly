package aisetup

import (
	"context"
	"sync"

	"github.com/mark8ly/marketplace-api/internal/aigateway"
	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
)

// Gateway list prices for DefaultModel (vertex-chat, Gemini Flash-Lite in asia-south1), USD per million tokens.
// Source: aws-foundation shared/agentgateway/runtime/models.json. An estimate: no tax, FX or cache discounts.
// shortcut: a constant, not read from the gateway; update it with the rate card or when the model changes.
const usdPerMInput, usdPerMOutput = 0.33, 2.75

// meter counts every call one run makes, so the staff console can show what AI setup costs.
type meter struct {
	ai JSONer
	mu sync.Mutex
	u  assistedonboarding.AIUsage
}

func (m *meter) JSON(ctx context.Context, system, user, schemaName string, schema map[string]any, out any) (aigateway.Usage, error) {
	u, err := m.ai.JSON(ctx, system, user, schemaName, schema, out)
	m.mu.Lock()
	m.u.Calls++
	m.u.InputTokens += u.InputTokens
	m.u.OutputTokens += u.OutputTokens
	m.mu.Unlock()
	return u, err
}

// Usage is the total so far, priced at the list rates.
func (m *meter) Usage() assistedonboarding.AIUsage {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.u
	u.USD = (float64(u.InputTokens)*usdPerMInput + float64(u.OutputTokens)*usdPerMOutput) / 1e6
	return u
}
