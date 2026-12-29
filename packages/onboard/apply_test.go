package onboard

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

type fakeCaller struct {
	mu    sync.Mutex
	calls []string
	have  map[string]string
	// couponStatus records the status sent with each created coupon.
	couponStatus []string
	couponBodies []map[string]any
}

func out(s string) (json.RawMessage, error) { return json.RawMessage(s), nil }

func jsonField(body []byte, name string) string {
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	s, _ := m[name].(string)
	return s
}

func (f *fakeCaller) Call(_ context.Context, method, rel string, payload any) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := json.Marshal(payload)
	key := method + " " + strings.SplitN(rel, "?", 2)[0]
	f.calls = append(f.calls, key)
	switch key {
	case "GET warehouses", "GET categories", "GET coupons", "GET products":
		if v, ok := f.have[key]; ok {
			return out(v)
		}
		return out(`{"data":[]}`)
	case "POST warehouses":
		return out(`{"data":{"id":"wh-` + strings.ToLower(jsonField(body, "name"))[:4] + `"}}`)
	case "POST categories":
		return out(`{"data":{"id":"cat-` + jsonField(body, "slug") + `"}}`)
	case "POST products":
		var req struct {
			Variants []struct {
				SKU string `json:"sku"`
			} `json:"variants"`
		}
		_ = json.Unmarshal(body, &req)
		o := `{"id":"p-` + jsonField(body, "handle") + `","variants":[`
		for i, v := range req.Variants {
			if i > 0 {
				o += ","
			}
			o += `{"id":"v-` + v.SKU + `","sku":"` + v.SKU + `"}`
		}
		return out(o + `]}`)
	case "POST coupons":
		f.couponStatus = append(f.couponStatus, jsonField(body, "status"))
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		f.couponBodies = append(f.couponBodies, m)
		return out(`{"data":{"id":"c1"}}`)
	case "GET branding":
		return out(`{"data":{"homepage_content":{"sections":[{"type":"text"}],"hero":{"heading":"old","enabled":false}}}}`)
	default:
		return out(`{"data":{}}`)
	}
}

func (f *fakeCaller) UploadProductImage(_ context.Context, productID, filename string, _ []byte, _ string, position int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("UPLOAD product %s %s %d", productID, filename, position))
	return nil
}

func (f *fakeCaller) UploadBrandingAsset(_ context.Context, kind, filename string, _ []byte, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "UPLOAD branding "+kind+" "+filename)
	return "https://cdn.example.test/" + filename, nil
}

func (f *fakeCaller) uploads() []string {
	var u []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "UPLOAD") {
			u = append(u, c)
		}
	}
	return u
}

func stepNamed(r Report, name string) *StepResult {
	for _, s := range r.Steps {
		if s.Step == name {
			return s
		}
	}
	return nil
}

func TestApplyCreatesInOrderAndMergesHero(t *testing.T) {
	plan := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	f := &fakeCaller{}
	report := Apply(context.Background(), f, plan, Options{})
	if report.Failed != 0 {
		t.Fatalf("failures: %+v", report)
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
	f := &fakeCaller{have: map[string]string{
		"GET categories": `{"data":[{"id":"1","slug":"shirts"},{"id":"2","slug":"linen-shirts"},{"id":"3","slug":"accessories"}]}`,
		"GET warehouses": `{"data":[{"id":"a","name":"Main warehouse"},{"id":"b","name":"Returns store"}]}`,
		"GET coupons":    `{"data":[{"code":"WELCOME10"},{"code":"SHIRTS5"}]}`,
		"GET products":   `{"data":[{"id":"p1","handle":"blue-shirt","variants":[{"id":"v1","sku":"BS-M"},{"id":"v2","sku":"BS-L"}]},{"id":"p2","handle":"white-shirt","variants":[{"id":"v3","sku":"WS-M-WHT"},{"id":"v4","sku":"WS-L-WHT"}]},{"id":"p3","handle":"leather-belt","variants":[{"id":"v5","sku":"LB-001"}]}]}`,
	}}
	if r := Apply(context.Background(), f, plan, Options{}); r.Failed != 0 {
		t.Fatalf("rerun failed: %+v", r)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "POST") {
			t.Errorf("rerun created something: %s", c)
		}
	}
	f.calls = nil
	Apply(context.Background(), f, plan, Options{DryRun: true})
	for _, c := range f.calls {
		if !strings.HasPrefix(c, "GET") {
			t.Errorf("dry run wrote: %s", c)
		}
	}
}

func TestProductImagesAreOrderedNumerically(t *testing.T) {
	images := fstest.MapFS{
		"products/x/10.jpg":    {Data: []byte("x")},
		"products/x/2.jpg":     {Data: []byte("x")},
		"products/x/1.png":     {Data: []byte("x")},
		"products/x/notes.txt": {Data: []byte("x")},
	}
	if got := strings.Join(ProductImageFiles(images, "x"), ","); got != "1.png,2.jpg,10.jpg" {
		t.Errorf("order = %s", got)
	}
	if ProductImageFiles(nil, "x") != nil {
		t.Error("nil images should list nothing")
	}
}

func TestProductBodyBuildsOptionsAndVariants(t *testing.T) {
	p := Product{Code: "s", Title: "S", Status: "active", Variants: []Variant{
		{SKU: "A", Price: "10", Opt1: "Size", Val1: "M"}, {SKU: "B", Price: "10", Opt1: "Size", Val1: "L"}}}
	raw, _ := json.Marshal(productBody(p, "cat-1"))
	s := string(raw)
	for _, want := range []string{`"options":[{"name":"Size","values":["M","L"]}]`, `"primary_category_id":"cat-1"`, `"option_values":[{"option_name":"Size","value":"M"}]`, `"price":10`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
}

func TestApplyWithoutImages(t *testing.T) {
	plan := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	f := &fakeCaller{}
	r := Apply(context.Background(), f, plan, Options{})
	if u := f.uploads(); len(u) != 0 {
		t.Errorf("uploads without images: %v", u)
	}
	if s := stepNamed(r, "products"); s == nil || len(s.Failed) != 0 {
		t.Errorf("products step: %+v", s)
	}
	files := 0
	for _, s := range plan.Storefront {
		if s.Kind == "file" {
			files++
		}
	}
	if s := stepNamed(r, "storefront"); files > 0 && (s == nil || len(s.Skipped) < files) {
		t.Errorf("storefront files should be skipped: %+v (want %d)", s, files)
	}
}

func TestStorefrontImageOutsideFolderIsSkipped(t *testing.T) {
	plan := &Plan{Storefront: []StorefrontSetting{{Field: "logo_url", Kind: "file", Value: "../../secret.png"}}}
	images := fstest.MapFS{"secret.png": {Data: []byte("\x89PNG\r\n\x1a\n0000")}}
	f := &fakeCaller{}
	r := Apply(context.Background(), f, plan, Options{Images: images})
	if u := f.uploads(); len(u) != 0 {
		t.Errorf("uploaded a file outside the folder: %v", u)
	}
	s := stepNamed(r, "storefront")
	if s == nil || len(s.Skipped) != 1 || !strings.HasPrefix(s.Skipped[0], "logo_url:") {
		t.Errorf("storefront step: %+v", s)
	}
}

func TestStorefrontImageInsideFolderUploads(t *testing.T) {
	plan := &Plan{Storefront: []StorefrontSetting{{Field: "logo_url", Kind: "file", Value: "logo.png"}}}
	images := fstest.MapFS{"brand/logo.png": {Data: []byte("\x89PNG\r\n\x1a\n0000")}}
	f := &fakeCaller{}
	r := Apply(context.Background(), f, plan, Options{Images: images})
	if u := f.uploads(); len(u) != 1 || u[0] != "UPLOAD branding logo logo.png" {
		t.Errorf("uploads = %v, report %+v", u, stepNamed(r, "storefront"))
	}
}

// A category the store already has under the same name is reused, even when the plan's code differs.
func TestApplyReusesACategoryWithTheSameName(t *testing.T) {
	plan := &Plan{Categories: []Category{{Code: "scarfs", Name: "Scarves"}}}
	f := &fakeCaller{have: map[string]string{"GET categories": `{"data":[{"id":"9","slug":"scarves","name":"Scarves "}]}`}}
	r := Apply(context.Background(), f, plan, Options{})
	for _, c := range f.calls {
		if c == "POST categories" {
			t.Fatal("created a second Scarves category")
		}
	}
	for _, s := range r.Steps {
		if s.Step == "categories" && s.Existing != 1 {
			t.Errorf("categories step = %+v, want 1 already there", s)
		}
	}
	if got := (&applier{ctx: context.Background(), c: f, plan: plan}).categories()["scarfs"]; got != "9" {
		t.Errorf("scarfs maps to %q, want the store's category 9", got)
	}
}

// A product already in the store is kept as it was. Its new sizes, their stock and its photos are not
// added, and that is reported as skipped with a reason: not a failure that "Create again" could fix.
func TestApplyKeptProductSkipsItsNewSizesInsteadOfFailing(t *testing.T) {
	plan := &Plan{
		Warehouses: []Warehouse{{Name: "Main"}},
		Products:   []Product{{Code: "black-tee", Title: "Black Tee", Status: "active", Variants: []Variant{{SKU: "TEE-M", Price: "20"}, {SKU: "TEE-L", Price: "20"}}}},
		Stock:      []StockLine{{SKU: "TEE-M", Warehouse: "Main", Qty: 5}, {SKU: "TEE-L", Warehouse: "Main", Qty: 5}},
	}
	f := &fakeCaller{have: map[string]string{
		"GET warehouses": `{"data":[{"id":"w1","name":"Main"}]}`,
		"GET products":   `{"data":[{"id":"p1","handle":"black-tee","variants":[{"id":"v1","sku":"OLD-1"}]}]}`,
	}}
	r := Apply(context.Background(), f, plan, Options{})
	if r.Failed != 0 {
		t.Fatalf("kept product's new sizes counted as failures: %+v", stepNamed(r, "stock"))
	}
	prod := stepNamed(r, "products")
	if prod.Existing != 1 || len(prod.Skipped) != 1 || !strings.Contains(prod.Skipped[0], "Black Tee") || !strings.Contains(prod.Skipped[0], "TEE-M") {
		t.Errorf("products step should name the sizes it did not add: %+v", prod)
	}
}

// AI setup creates discount codes paused; a staff or CLI import keeps them live.
func TestApplyPausesDiscountsWhenAsked(t *testing.T) {
	plan := loadTemplate(t, "mark8ly-onboarding-example.xlsx")
	if len(plan.Discounts) == 0 {
		t.Fatal("template has no discounts to test")
	}
	live := &fakeCaller{}
	Apply(context.Background(), live, plan, Options{})
	for _, s := range live.couponStatus {
		if s != "" {
			t.Errorf("default import sent status %q, want none", s)
		}
	}
	held := &fakeCaller{}
	Apply(context.Background(), held, plan, Options{PauseDiscounts: true})
	if len(held.couponStatus) != len(plan.Discounts) {
		t.Fatalf("created %d coupons, want %d", len(held.couponStatus), len(plan.Discounts))
	}
	for _, s := range held.couponStatus {
		if s != "disabled" {
			t.Errorf("paused import sent status %q, want disabled", s)
		}
	}
}

// Dates in a seller's file are days where the store is; the API resolves them in the store's timezone.
func TestApplySendsDiscountDatesAsStoreDays(t *testing.T) {
	plan := &Plan{Discounts: []Discount{{Code: "WINTER10", Type: "percentage", Applies: "all", Value: "10", Starts: "2027-01-01", Ends: "2027-02-28"}}}
	f := &fakeCaller{}
	Apply(context.Background(), f, plan, Options{})
	if len(f.couponBodies) != 1 {
		t.Fatalf("coupons created = %d", len(f.couponBodies))
	}
	b := f.couponBodies[0]
	if b["starts_on"] != "2027-01-01" || b["ends_on"] != "2027-02-28" {
		t.Errorf("dates sent = %v / %v, want plain days", b["starts_on"], b["ends_on"])
	}
	if _, ok := b["ends_at"]; ok {
		t.Errorf("ends_at = %v, should not be pinned to UTC", b["ends_at"])
	}
}
