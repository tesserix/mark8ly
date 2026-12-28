package aisetup

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/aigateway"
)

type usageAI struct {
	u   aigateway.Usage
	err error
}

func (a usageAI) JSON(context.Context, string, string, string, map[string]any, any) (aigateway.Usage, error) {
	return a.u, a.err
}

// Every call through the meter counts, failed ones included (the gateway still bills what it returned).
func TestMeterSumsEveryCall(t *testing.T) {
	m := &meter{ai: usageAI{u: aigateway.Usage{InputTokens: 1_000_000, OutputTokens: 100_000}}}
	for i := 0; i < 2; i++ {
		_, _ = m.JSON(context.Background(), "", "", "", nil, nil)
	}
	m.ai = usageAI{u: aigateway.Usage{InputTokens: 10}, err: errors.New("bad output")}
	_, _ = m.JSON(context.Background(), "", "", "", nil, nil)

	got := m.Usage()
	if got.Calls != 3 || got.InputTokens != 2_000_010 || got.OutputTokens != 200_000 {
		t.Fatalf("usage = %+v", got)
	}
	// vertex-chat: $0.33 in, $2.75 out per million tokens.
	if want := (2_000_010*0.33 + 200_000*2.75) / 1e6; math.Abs(got.USD-want) > 1e-9 {
		t.Errorf("usd = %v, want %v", got.USD, want)
	}
}
