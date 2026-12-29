package onboard

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlanSheetsRoundTrip(t *testing.T) {
	p := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	got := Validate(*p)
	if len(got.Issues) != 0 {
		t.Fatalf("issues after round trip: %+v", got.Issues)
	}
	p.Warnings, got.Warnings = nil, nil
	if !reflect.DeepEqual(*p, got) {
		t.Errorf("round trip changed the plan\nwant %+v\ngot  %+v", *p, got)
	}
}

// An AI plan is untrusted: every per-row rule the workbook path applies must apply to it too.
func TestValidateCatchesBadAIPlan(t *testing.T) {
	bad := Plan{
		Categories: []Category{{Code: "shirts", Name: "Shirts"}},
		Products: []Product{
			{Code: "no-variants", Title: "Nothing to sell", Category: "shirts", Status: "active"},
			{Code: "bad-price", Title: "Bad price", Category: "shirts", Status: "active", Variants: []Variant{{SKU: "BP-1", Price: "ten"}}},
			{Code: "ghost-cat", Title: "Ghost", Category: "ghost", Status: "active", Variants: []Variant{{SKU: "GC-1", Price: "5"}}},
			{Code: "Bad Code", Title: "Bad code", Category: "shirts", Status: "active", Variants: []Variant{{SKU: "BC-1", Price: "5"}}},
			{Code: "ok", Title: "Fine", Category: "shirts", Status: "active", Variants: []Variant{{SKU: "OK-1", Price: "5"}}},
		},
		Storefront: []StorefrontSetting{{Field: "color_text", Value: "red"}, {Field: "custom_css", Value: "body{}"}},
	}
	got := Validate(bad)
	text := ""
	for _, i := range got.Issues {
		text += i.Message + "|"
	}
	for _, want := range []string{"price must be a number", "not in the Categories tab", "product code must be lower-case", "use a colour", "no-variants has no SKU and price"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing issue %q in %s", want, text)
		}
	}
	refs := map[string]bool{}
	for _, i := range got.Issues {
		refs[i.Ref] = true
	}
	for _, r := range []string{"no-variants", "bad-price", "Bad Code"} {
		if !refs[r] {
			t.Errorf("no issue names %q: %+v", r, got.Issues)
		}
	}
	codes := []string{}
	for _, pr := range got.Products {
		codes = append(codes, pr.Code)
	}
	if strings.Join(codes, ",") != "ghost-cat,ok" {
		t.Errorf("products kept = %v (no-variants, bad-price and Bad Code must be dropped)", codes)
	}
	if len(got.Storefront) != 0 {
		t.Errorf("unknown or invalid storefront fields kept: %+v", got.Storefront)
	}
}

func TestReadSheetsCSV(t *testing.T) {
	data := []byte("Handle,Title,Variant Price\r\nblue-shirt,\"Blue, linen\",59.00\r\n")
	got, err := ReadSheets("export.csv", data)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][][]string{"export": {{"Handle", "Title", "Variant Price"}, {"blue-shirt", "Blue, linen", "59.00"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if _, err := ReadSheets("notes.txt", data); err == nil {
		t.Error("a .txt file must be refused")
	}
}

func TestValidateNamesEveryMissingWarehouseFieldAtOnce(t *testing.T) {
	v := Validate(Plan{Warehouses: []Warehouse{{Name: "Main warehouse", Country: "BE"}}})
	if len(v.Issues) != 1 || v.Issues[0].Message != "address line 1, city, postcode and contact phone are required; carriers need the phone to quote and book" {
		t.Fatalf("issues = %+v", v.Issues)
	}
}

func TestValidatePointsAnUnknownCategoryAtItsProduct(t *testing.T) {
	v := Validate(Plan{Products: []Product{{Code: "moss-scarf", Title: "Moss Scarf", Status: "active", Category: "Scarves", Variants: []Variant{{SKU: "M1", Price: "25.00"}}}}})
	for _, is := range v.Issues {
		if is.Sheet == "Products" && is.Ref == "moss-scarf" && strings.Contains(is.Message, "Scarves") {
			return
		}
	}
	t.Fatalf("no issue points at moss-scarf: %+v", v.Issues)
}

func TestValidatePointsAnOptionProblemAtItsProduct(t *testing.T) {
	v := Validate(Plan{Products: []Product{{Code: "coral-cap", Title: "Coral Cap", Status: "active", Variants: []Variant{
		{SKU: "C-S", Price: "15.00", Opt1: "Colour", Val1: "Coral"}, {SKU: "C-M", Price: "15.00", Opt1: "Colour", Val1: "Coral"}}}}})
	for _, is := range v.Issues {
		if is.Ref == "coral-cap" && strings.Contains(is.Message, "same option values") {
			return
		}
	}
	t.Fatalf("no option issue points at coral-cap: %+v", v.Issues)
}
