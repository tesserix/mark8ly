package admin

import (
	"bytes"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestShippitSyncErrorsDoNotExposeProviderDetails(t *testing.T) {
	var logs bytes.Buffer
	h := ShipmentsHandler{logger: slog.New(slog.NewJSONHandler(&logs, nil))}
	var summary SyncSummary
	h.recordSyncOutcome(&summary, &sync.Mutex{}, openShipment{Carrier: "shippit"}, false, errors.New("PPsynthetic buyer@example.invalid"))
	require.Equal(t, 1, summary.Errors)
	require.NotContains(t, logs.String(), "PPsynthetic")
	require.NotContains(t, logs.String(), "buyer@example.invalid")
	require.Equal(t, []string{"shipment tracking failed"}, summary.ErrorSamples)
}
