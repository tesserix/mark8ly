package account

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSlackDeletedNoticeLeavesOutEmailAndFreeText(t *testing.T) {
	var got string
	h := NewSlackTenantDeletedNoticeHandler(func(_ context.Context, msgID, text string) error {
		if msgID != "mark8ly-deleted-t-1" {
			t.Errorf("msgID = %q", msgID)
		}
		got = text
		return nil
	})
	payload, _ := json.Marshal(deletedNotice{
		TenantID: "t-1", Name: "Bondi Store", OwnerEmail: "jane@example.com", StoreSlugs: []string{"bondi"},
		SignedUpAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), DeletedAt: time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC),
		Reason: "no_orders", ReasonDetail: "call me on 0400 000 000",
		Counts: map[string]int64{"products": 3, "orders": 0, "payment_gateway_configs": 1},
	})
	if err := h(t.Context(), payload); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"store deleted", "Bondi Store", "bondi", "*Days active:* 10", "Not getting orders", "*Products:* 3", "*Payments connected:* yes", "t-1"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, bad := range []string{"jane@example.com", "0400", "call me"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q leaked into %q", bad, got)
		}
	}
}

func TestSlackDeletedNoticeHandlesMissingReasonAndCounts(t *testing.T) {
	var got string
	h := NewSlackTenantDeletedNoticeHandler(func(_ context.Context, _ string, text string) error { got = text; return nil })
	if err := h(t.Context(), json.RawMessage(`{"tenant_id":"t-2","name":"X"}`)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "*Reason:* not given") || !strings.Contains(got, "counts unavailable") {
		t.Errorf("got %q", got)
	}
}
