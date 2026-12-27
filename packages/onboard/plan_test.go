package onboard

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

const templates = "../../apps/admin/public/templates/assisted-onboarding/"

func loadTemplate(t *testing.T, name string) *Plan {
	t.Helper()
	f, err := os.Open(templates + name)
	if err != nil {
		t.Skip("template not present")
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	wb, err := OpenWorkbook(f, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	return BuildPlan(wb)
}

func TestExampleWorkbookIsValid(t *testing.T) {
	p := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	if len(p.Issues) != 0 {
		t.Fatalf("issues: %+v", p.Issues)
	}
	got := p.Counts()
	for k, want := range map[string]int{"categories": 3, "products": 3, "variants": 5, "warehouses": 2, "stock_rows": 6, "discounts": 2} {
		if got[k] != want {
			t.Errorf("%s = %d, want %d", k, got[k], want)
		}
	}
	if p.Policy == "" || got["storefront_settings"] < 20 {
		t.Errorf("policy or storefront missing: %q, %d settings", p.Policy, got["storefront_settings"])
	}
}

func TestBlankTemplateIsValidAndEmpty(t *testing.T) {
	p := loadTemplate(t, "mark8ly-onboarding-template.xlsx")
	if len(p.Issues) != 0 || len(p.Products) != 0 || p.Policy != "" {
		t.Fatalf("blank template should plan nothing: %+v", p)
	}
}

func sheet(rows ...[]string) [][]string { return rows }

func TestPlanRejectsBrokenReferences(t *testing.T) {
	wb := &Workbook{sheets: map[string][][]string{
		"Categories": sheet([]string{"Category code *", "Category name *", "Parent category code"}, []string{"shirts", "Shirts", "ghost"}),
		"Products": sheet(
			[]string{"Product code *", "Product title *", "Category *", "Status *", "SKU *", "Price *"},
			[]string{"a", "A", "nope", "active", "S1", "10"},
			[]string{"b", "B", "shirts", "active", "S1", "10"},
			[]string{"c", "C", "shirts", "live", "S3", "5"},
			[]string{"d", "D", "shirts", "active", "S4", "-1"}),
		"Warehouses": sheet([]string{"Warehouse name *", "Address line 1 *", "City *", "Postcode *", "Country code *"}),
		"Stock":      sheet([]string{"SKU *", "Warehouse *", "Quantity on hand *"}, []string{"S1", "Main", "5"}),
		"Discounts":  sheet([]string{"Discount code *", "Type *", "Value *", "Applies to *"}),
		"Policies":   sheet([]string{"Policy *", "Policy text *"}),
		"Storefront": sheet([]string{"Group", "Setting", "Your value *", "Help", "Field name"}, []string{"", "", "red", "", "color_text"}, []string{"", "", "maybe", "", "hero.enabled"}),
	}}
	p := BuildPlan(wb)
	text := ""
	for _, i := range p.Issues {
		text += i.Message + "|"
	}
	for _, want := range []string{"unknown parent", "not in the Categories tab", "duplicate SKU S1", "status must be active or draft", "price must be a number", "not in the Warehouses tab", "use a colour", "use yes or no"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing issue %q in %s", want, text)
		}
	}
}

func TestExcelDateSerialsAndNumbers(t *testing.T) {
	if d, ok := parseDay("46388"); !ok || d != "2027-01-01" {
		t.Errorf("serial date = %q %v", d, ok)
	}
	if d, ok := parseDay("2027-03-31"); !ok || d != "2027-03-31" {
		t.Errorf("iso date = %q", d)
	}
	if _, ok := parseDay("31/03/2027"); ok {
		t.Error("ambiguous date accepted")
	}
	if n, ok := parseCount("2.5"); ok {
		t.Errorf("fractional count accepted: %d", n)
	}
}

func roundTrip(t *testing.T, p *Plan) *Plan {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var out Plan
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

func TestPlanJSONRoundTrip(t *testing.T) {
	p := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	p.Issues, p.Warnings = nil, nil
	decoded := roundTrip(t, p)
	CrossCheck(p)
	CrossCheck(decoded)
	if !reflect.DeepEqual(p, decoded) {
		t.Fatalf("plan changed through JSON:\n%+v\n%+v", p, decoded)
	}
	if len(decoded.Issues) != 0 {
		t.Fatalf("issues after round trip: %+v", decoded.Issues)
	}

	broken := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	broken.Issues, broken.Warnings = nil, nil
	broken.Products[0].Category = "missing"
	again := roundTrip(t, broken)
	CrossCheck(broken)
	CrossCheck(again)
	if len(broken.Issues) == 0 || !reflect.DeepEqual(broken.Issues, again.Issues) {
		t.Fatalf("issues differ: %+v vs %+v", broken.Issues, again.Issues)
	}
}

// The API refuses a warehouse without a phone (carriers need it), so check says so before apply.
func TestWarehouseNeedsPhone(t *testing.T) {
	head := []string{"Warehouse name *", "Address line 1 *", "City *", "Postcode *", "Country code *", "Contact phone *"}
	wb := &Workbook{sheets: map[string][][]string{
		"Warehouses": sheet(head, []string{"Main", "1 St", "Melbourne", "3000", "AU", "+61400000000"}, []string{"Returns", "2 Rd", "Sydney", "2000", "AU", ""}),
	}}
	p := BuildPlan(wb)
	if len(p.Warehouses) != 1 || p.Warehouses[0].Name != "Main" {
		t.Fatalf("warehouses = %+v", p.Warehouses)
	}
	found := false
	for _, i := range p.Issues {
		found = found || (i.Sheet == "Warehouses" && i.Row == 3 && strings.Contains(i.Message, "phone"))
	}
	if !found {
		t.Errorf("no phone issue for row 3: %+v", p.Issues)
	}
}
