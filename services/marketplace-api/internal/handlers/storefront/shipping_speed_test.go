package storefront

import "testing"

func quote(name, price string) shippingRateResponse {
	return shippingRateResponse{ServiceName: name, Price: price, Service: name}
}

// The ten AU quotes from order 3 become three options.
func TestGroupBySpeedAUQuotes(t *testing.T) {
	in := []shippingRateResponse{
		quote("CouriersPlease · Domestic Parcel", "10.27"),
		quote("Aramex AU · Priority", "9.56"),
		quote("Aramex AU · Standard", "6.72"),
		quote("Aramex AU · Leave at Door", "5.69"),
		quote("Aramex AU · Signature Required", "7.94"),
		quote("standard", "6.21"),  // Shippit Aramex
		quote("standard", "9.29"),  // Shippit CouriersPlease
		quote("standard", "28.63"), // Shippit Allied Express Overnight: carrier name must not count
		quote("standard", "47.69"),
		quote("express", "48.08"),
	}
	got := groupBySpeed(in)
	want := []struct{ tier, name, price string }{{"standard", "Standard", "6.21"}, {"express", "Express", "9.56"}}
	if len(got) != len(want) {
		t.Fatalf("got %d options: %+v", len(got), got)
	}
	for i, w := range want {
		if got[i].Tier != w.tier || got[i].Name != w.name || got[i].Price != w.price {
			t.Errorf("option %d = %s/%s/%s, want %+v", i, got[i].Tier, got[i].Name, got[i].Price, w)
		}
	}
}

func TestGroupBySpeedKeepsOvernightAndOnlyAddOns(t *testing.T) {
	got := groupBySpeed([]shippingRateResponse{quote("TNT · Overnight Express", "31.25"), quote("TNT · Road Express", "20.00")})
	if len(got) != 2 || got[0].Tier != "express" || got[1].Tier != "overnight" {
		t.Fatalf("got %+v", got)
	}
	only := groupBySpeed([]shippingRateResponse{quote("Aramex · Leave at Door", "5.00")})
	if len(only) != 1 || only[0].Name != "Standard" {
		t.Fatalf("an add-on must still show when it is all there is: %+v", only)
	}
	if len(groupBySpeed(nil)) != 0 {
		t.Fatal("no quotes, no options")
	}
}
