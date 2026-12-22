package admin

import "testing"

func TestValidateWarehouseWriteRequiresRegionWhereCarriersDo(t *testing.T) {
	base := WarehouseWriteRequest{
		Name: "Bondi", Line1: "1 Campbell Pde", City: "Bondi Beach",
		PostalCode: "2026", Phone: "+61290000000",
	}

	cases := []struct {
		name    string
		country string
		region  string
		wantErr bool
	}{
		{"AU without a state", "AU", "", true},
		{"AU with blank state", "au", "  ", true},
		{"AU with a state", "AU", "NSW", false},
		{"US without a state", "US", "", true},
		{"NZ without a region", "NZ", "", false},
		{"GB without a region", "GB", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base
			req.CountryCode = tc.country
			req.Region = tc.region
			err := validateWarehouseWrite(req)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateWarehouseWrite(%s, %q) error = %v, wantErr %v",
					tc.country, tc.region, err, tc.wantErr)
			}
		})
	}
}

func TestValidateWarehouseWriteChecksPostcodeAndPhone(t *testing.T) {
	base := WarehouseWriteRequest{
		Name: "Pune", Line1: "1 Test Road", City: "Pune", Region: "MH",
		CountryCode: "IN", PostalCode: "411001", Phone: "+91 98200 12345",
	}
	if err := validateWarehouseWrite(base); err != nil {
		t.Fatalf("valid warehouse refused: %v", err)
	}
	badPIN := base
	badPIN.PostalCode = "12AB"
	if err := validateWarehouseWrite(badPIN); err == nil {
		t.Error("PIN 12AB accepted for an Indian warehouse")
	}
	badPhone := base
	badPhone.Phone = "123"
	if err := validateWarehouseWrite(badPhone); err == nil {
		t.Error("phone 123 accepted")
	}
}
