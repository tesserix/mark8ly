package giftcard

import (
	"context"
	"strings"
	"testing"
)

func TestRender_KeepsFontStacks(t *testing.T) {
	_, html, _, err := renderDelivery(context.Background(), nil, sampleDeliveryInput())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(html, "ZgotmplZ") {
		t.Fatal("font-family was sanitised to ZgotmplZ")
	}
	if !strings.Contains(html, "Source Serif 4") {
		t.Error("default heading font stack missing from html")
	}
}
