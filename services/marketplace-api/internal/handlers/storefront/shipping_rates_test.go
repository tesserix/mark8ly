package storefront

import "testing"

func TestShiprocketDevelopmentEligibility(t *testing.T) {
	if !eligibleShippingConnection("mark8ly_mock_shiprocket", []string{"delhivery"}) || eligibleShippingConnection("shiprocket", []string{"delhivery"}) {
		t.Fatal("only the managed Shiprocket simulation is eligible")
	}
}
