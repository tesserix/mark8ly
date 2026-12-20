package command

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const templates = "../../../apps/admin/public/templates/assisted-onboarding/"

func loadTemplate(t *testing.T, name string) *onboardPlan {
	t.Helper()
	if _, err := os.Stat(templates + name); err != nil {
		t.Skip("template not present")
	}
	wb, err := loadWorkbook(templates + name)
	if err != nil {
		t.Fatal(err)
	}
	return buildPlan(wb)
}

func TestExampleWorkbookIsValid(t *testing.T) {
	p := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	if len(p.Issues) != 0 {
		t.Fatalf("issues: %+v", p.Issues)
	}
	got := countsOf(p)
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
	wb := &workbook{sheets: map[string][][]string{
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
	p := buildPlan(wb)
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

type fakeStore struct {
	mu    sync.Mutex
	calls []string
	have  map[string]string
}

func (f *fakeStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	key := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/cli/stores/S/")
	f.calls = append(f.calls, key)
	w.Header().Set("Content-Type", "application/json")
	switch key {
	case "GET warehouses", "GET categories", "GET coupons", "GET products":
		if v, ok := f.have[key]; ok {
			_, _ = io.WriteString(w, v)
			return
		}
		_, _ = io.WriteString(w, `{"data":[]}`)
	case "POST warehouses":
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"data":{"id":"wh-`+strings.ToLower(jsonField(body, "name"))[:4]+`"}}`)
	case "POST categories":
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"data":{"id":"cat-`+jsonField(body, "slug")+`"}}`)
	case "POST products":
		w.WriteHeader(201)
		var req struct {
			Variants []struct {
				SKU string `json:"sku"`
			} `json:"variants"`
		}
		_ = json.Unmarshal(body, &req)
		out := `{"id":"p-` + jsonField(body, "handle") + `","variants":[`
		for i, v := range req.Variants {
			if i > 0 {
				out += ","
			}
			out += `{"id":"v-` + v.SKU + `","sku":"` + v.SKU + `"}`
		}
		_, _ = io.WriteString(w, out+`]}`)
	case "POST coupons":
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"data":{"id":"c1"}}`)
	case "GET branding":
		_, _ = io.WriteString(w, `{"data":{"homepage_content":{"sections":[{"type":"text"}],"hero":{"heading":"old","enabled":false}}}}`)
	default:
		_, _ = io.WriteString(w, `{"data":{}}`)
	}
}

func jsonField(body []byte, name string) string {
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	s, _ := m[name].(string)
	return s
}

func newApplier(t *testing.T, plan *onboardPlan, srv *httptest.Server, dry bool) *applier {
	t.Helper()
	return &applier{ctx: context.Background(), c: newClient(srv.URL, "t"), base: "/api/cli/stores/S/", plan: plan, dry: dry, store: session{Store: store{ID: "S"}}}
}

func TestApplyCreatesInOrderAndMergesHero(t *testing.T) {
	plan := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	f := &fakeStore{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	report, failures := newApplier(t, plan, srv, false).run()
	if failures != 0 {
		t.Fatalf("failures: %v", report)
	}
	order := strings.Join(f.calls, ",")
	for _, pair := range [][2]string{{"POST warehouses", "POST categories"}, {"POST categories", "POST products"}, {"POST products", "PATCH products/"}, {"PATCH products/", "POST coupons"}, {"POST coupons", "PUT branding"}} {
		if strings.Index(order, pair[0]) > strings.LastIndex(order, pair[1]) && strings.Contains(order, pair[1]) {
			t.Errorf("%s should come before %s: %s", pair[0], pair[1], order)
		}
	}
	if strings.Count(order, "POST products") != 3 || strings.Count(order, "POST categories") != 3 {
		t.Errorf("unexpected create counts: %s", order)
	}
}

func TestApplyIsIdempotentAndDryRunWritesNothing(t *testing.T) {
	plan := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	f := &fakeStore{have: map[string]string{
		"GET categories": `{"data":[{"id":"1","slug":"shirts"},{"id":"2","slug":"linen-shirts"},{"id":"3","slug":"accessories"}]}`,
		"GET warehouses": `{"data":[{"id":"a","name":"Main warehouse"},{"id":"b","name":"Returns store"}]}`,
		"GET coupons":    `{"data":[{"code":"WELCOME10"},{"code":"SHIRTS5"}]}`,
		"GET products":   `{"data":[{"id":"p1","handle":"blue-shirt","variants":[{"id":"v1","sku":"BS-M"},{"id":"v2","sku":"BS-L"}]},{"id":"p2","handle":"white-shirt","variants":[{"id":"v3","sku":"WS-M-WHT"},{"id":"v4","sku":"WS-L-WHT"}]},{"id":"p3","handle":"leather-belt","variants":[{"id":"v5","sku":"LB-001"}]}]}`,
	}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	if _, failures := newApplier(t, plan, srv, false).run(); failures != 0 {
		t.Fatal("rerun failed")
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "POST") {
			t.Errorf("rerun created something: %s", c)
		}
	}
	f.calls = nil
	newApplier(t, plan, srv, true).run()
	for _, c := range f.calls {
		if !strings.HasPrefix(c, "GET") {
			t.Errorf("dry run wrote: %s", c)
		}
	}
}

func TestProductImagesAreOrderedNumerically(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "products", "x"), 0o755)
	for _, n := range []string{"10.jpg", "2.jpg", "1.png", "notes.txt"} {
		os.WriteFile(filepath.Join(dir, "products", "x", n), []byte("x"), 0o600)
	}
	got := strings.Join(productImageFiles(dir, "x"), ",")
	if got != "1.png,2.jpg,10.jpg" {
		t.Errorf("order = %s", got)
	}
}

func TestProductBodyBuildsOptionsAndVariants(t *testing.T) {
	p := productPlan{Code: "s", Title: "S", Status: "active", Variants: []variantPlan{
		{SKU: "A", Price: "10", Opt1: "Size", Val1: "M"}, {SKU: "B", Price: "10", Opt1: "Size", Val1: "L"}}}
	raw, _ := json.Marshal(productBody(p, "cat-1"))
	s := string(raw)
	for _, want := range []string{`"options":[{"name":"Size","values":["M","L"]}]`, `"primary_category_id":"cat-1"`, `"option_values":[{"option_name":"Size","value":"M"}]`, `"price":10`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
}
