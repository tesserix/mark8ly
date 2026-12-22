package orderdoc

import (
	"context"
	"strings"
	"testing"
)

func TestRender_AllKinds_KeepFontStacks(t *testing.T) {
	for _, kind := range []Kind{KindInvoice, KindReceipt, KindCancellation, KindRefund, KindShipmentDispatched} {
		_, html, _, err := render(context.Background(), nil, kind, sampleInput("ORD-1"), false)
		if err != nil {
			t.Fatalf("%v: render: %v", kind, err)
		}
		if strings.Contains(html, "ZgotmplZ") {
			t.Errorf("%v: font-family was sanitised to ZgotmplZ", kind)
		}
	}
}
