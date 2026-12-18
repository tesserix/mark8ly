//go:build integration

package country_test

import (
	"testing"

	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Sign-up, tax, EU VAT and shipping all accept Ireland; without its row an
// Irish store had no currency, tax rate or payment providers at checkout.
func TestIrelandIsASupportedCountry(t *testing.T) {
	db := testdb.NewDB(t)
	var sc country.SupportedCountry
	if err := db.Where("country_code = ?", "IE").First(&sc).Error; err != nil {
		t.Fatalf("no IE row: %v", err)
	}
	if !sc.IsActive || sc.CurrencyCode != "EUR" || sc.TaxRate == nil || *sc.TaxRate != 23 {
		t.Fatalf("IE row = %+v", sc)
	}
}

// Sign-up offers New Zealand (ShipEngine ships there) and tax labels it GST;
// without its row an NZ store had no currency, tax rate or payment providers.
func TestNewZealandIsASupportedCountry(t *testing.T) {
	db := testdb.NewDB(t)
	var sc country.SupportedCountry
	if err := db.Where("country_code = ?", "NZ").First(&sc).Error; err != nil {
		t.Fatalf("no NZ row: %v", err)
	}
	if !sc.IsActive || sc.CurrencyCode != "NZD" || sc.TaxRate == nil || *sc.TaxRate != 15 {
		t.Fatalf("NZ row = %+v", sc)
	}
}
