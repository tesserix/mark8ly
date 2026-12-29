package aisetup

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/aigateway"
	"github.com/mark8ly/onboard"
)

// fakeAI answers each call with the next canned chunk and records the prompts.
type fakeAI struct {
	answers []string
	prompts []string
}

func (f *fakeAI) JSON(_ context.Context, _, user, _ string, _ map[string]any, out any) (aigateway.Usage, error) {
	f.prompts = append(f.prompts, user)
	a := f.answers[0]
	f.answers = f.answers[1:]
	return aigateway.Usage{InputTokens: 100, OutputTokens: 50}, json.Unmarshal([]byte(a), out)
}

func shopify(rows int) []SheetFile {
	r := [][]string{{"Handle", "Title", "Type", "Option1 Name", "Option1 Value", "Variant SKU", "Variant Price", "Variant Inventory Qty"}}
	for i := 0; i < rows; i++ {
		r = append(r, []string{"shirt", "Linen shirt", "Shirts", "Size", []string{"S", "M", "L"}[i%3], "", "59.00", "4"})
	}
	return []SheetFile{{File: "products_export.csv", Sheet: "products_export", Rows: r}}
}

const empty = `"categories":[],"warehouses":[],"stock":[],"discounts":[],"return_policy":"","notes":[],"not_imported":[]`

func variant(sku, price, val string, row int) string {
	return `{"sku":"` + sku + `","price":"` + price + `","compare_at":"","cost":"","weight_grams":0,"barcode":"","option1_name":"Size","option1_value":"` + val +
		`","option2_name":"","option2_value":"","sheet":"S1","row":` + itoa(row) + `}`
}

// Each part repeats the same tidy-up notes; the seller sees each once, and the warehouse
// fallback once, from us, not one paraphrase per part.
func TestMapNotesOnceAndOneWarehouseNote(t *testing.T) {
	files := shopify(ChunkRows + 2)
	chunk := func(row int, note string) string {
		return `{"categories":[],"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"","status":"active","tags":[],"variants":[` + variant("", "59.00", "S", row) + `]}],"warehouses":[],` +
			`"stock":[{"sku":"","warehouse":"Main warehouse","qty":4,"sheet":"S1","row":` + itoa(row) + `}],"discounts":[],"return_policy":"","notes":["Merged Shirt and Shirts","` + note + `"],"not_imported":[]}`
	}
	ai := &fakeAI{answers: []string{chunk(2, "Used Main warehouse because no locations were given."), chunk(ChunkRows+2, "Assigned stock to main warehouse as no address was provided.")}}
	shop := onboard.Warehouse{Name: "Gent shop", Line1: "Veldstraat 1", City: "Gent", Postcode: "9000", Country: "BE", Phone: "1"}
	res, err := Map(context.Background(), ai, files, Store{Country: "BE", Warehouses: []onboard.Warehouse{shop}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Merged Shirt and Shirts", "2 SKUs were missing; we made them from the product code", "Your files gave no address for Main warehouse, so its stock goes to your warehouse Gent shop."}
	if !reflect.DeepEqual(res.Notes, want) {
		t.Errorf("notes = %q, want %q", res.Notes, want)
	}
}

// The model sometimes drops an option (Size) and leaves rows that differ only by it; the
// column in the file that tells them apart becomes the option again.
func TestMapRestoresADroppedOptionFromTheFile(t *testing.T) {
	files := []SheetFile{{File: "catalogue.xlsx", Sheet: "Sheet1", Rows: [][]string{
		{"Product", "Category", "Colour", "Size", "SKU", "Price (EUR)", "Stock", "Description"},
		{"Coral Cap", "Caps", "Coral", "S", "CAP-COR-S", "15.00", "8", "A coral cap."},
		{"Coral Cap", "Caps", "Coral", "M", "CAP-COR-M", "15.00", "9", ""},
		{"Coral Cap", "Caps", "Coral", "L", "CAP-COR-L", "20.00", "29", ""},
	}}}
	v := func(sku, price string, row int) string {
		return `{"sku":"` + sku + `","price":"` + price + `","compare_at":"","cost":"","weight_grams":0,"barcode":"","option1_name":"Colour","option1_value":"Coral","option2_name":"","option2_value":"","sheet":"S1","row":` + itoa(row) + `}`
	}
	out := `{"categories":[],"products":[{"code":"coral-cap","title":"Coral Cap","description":"","category":"","status":"active","tags":[],"variants":[` +
		v("CAP-COR-S", "15.00", 2) + `,` + v("CAP-COR-M", "15.00", 3) + `,` + v("CAP-COR-L", "20.00", 4) + `]}],` + empty + `}`
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, files, Store{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range res.Plan.Products[0].Variants {
		got = append(got, x.Opt1+"="+x.Val1+","+x.Opt2+"="+x.Val2)
	}
	if want := []string{"Colour=Coral,Size=S", "Colour=Coral,Size=M", "Colour=Coral,Size=L"}; !reflect.DeepEqual(got, want) {
		t.Errorf("variants = %v, want %v", got, want)
	}
	for _, is := range onboard.Validate(res.Plan).Issues {
		if strings.Contains(is.Message, "option") {
			t.Errorf("option issue left: %+v", is)
		}
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "Size option") {
		t.Errorf("notes = %q, want one note about the Size option", res.Notes)
	}
}

// Rows that differ only by SKU and price really are duplicates; nothing is invented to split them.
func TestMapLeavesRealDuplicateRowsFlagged(t *testing.T) {
	files := []SheetFile{{File: "c.csv", Sheet: "c", Rows: [][]string{
		{"Product", "Colour", "SKU", "Price"}, {"Coral Cap", "Coral", "C-1", "15.00"}, {"Coral Cap", "Coral", "C-2", "16.00"},
	}}}
	v := func(sku, price string, row int) string {
		return `{"sku":"` + sku + `","price":"` + price + `","compare_at":"","cost":"","weight_grams":0,"barcode":"","option1_name":"Colour","option1_value":"Coral","option2_name":"","option2_value":"","sheet":"S1","row":` + itoa(row) + `}`
	}
	out := `{"categories":[],"products":[{"code":"coral-cap","title":"Coral Cap","description":"","category":"","status":"active","tags":[],"variants":[` + v("C-1", "15.00", 2) + `,` + v("C-2", "16.00", 3) + `]}],` + empty + `}`
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, files, Store{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o := res.Plan.Products[0].Variants[1]; o.Opt2 != "" || o.Val2 != "" {
		t.Errorf("variant = %+v, want no option added", o)
	}
}

func TestMapMergesChunks(t *testing.T) {
	files := shopify(ChunkRows + 2) // two calls: rows 2..ChunkRows+1, then the last two
	first := `{"categories":[{"code":"shirts","name":"Shirts","parent":"","description":""}],"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"shirts","status":"active","tags":[],"variants":[` +
		variant("", "59.00", "S", 2) + `,` + variant("", "59", "M", 3) + `]}],"warehouses":[],"stock":[],"discounts":[],"return_policy":"","notes":["Merged Shirt and Shirts"],"not_imported":[]}`
	second := `{"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"shirts","status":"active","tags":[],"variants":[` +
		variant("", "59.00", "L", ChunkRows+3) + `]}],` + empty + `}`
	ai := &fakeAI{answers: []string{first, second}}
	var seen []string
	res, err := Map(context.Background(), ai, files, Store{Name: "Acme", Country: "AU"}, func(part, parts int) { seen = append(seen, itoa(part)+"/"+itoa(parts)) })
	if err != nil {
		t.Fatal(err)
	}
	if len(ai.prompts) != 2 {
		t.Fatalf("calls = %d, want 2", len(ai.prompts))
	}
	if !reflect.DeepEqual(seen, []string{"1/2", "2/2"}) {
		t.Errorf("progress = %v, want each part announced before its call", seen)
	}
	if !strings.Contains(ai.prompts[1], "shirts") || !strings.Contains(ai.prompts[1], "row "+itoa(ChunkRows+2)) {
		t.Errorf("second call must carry the categories found so far and its own rows:\n%s", ai.prompts[1])
	}
	if strings.Contains(ai.prompts[1], "\n2\tshirt") {
		t.Errorf("second call repeats rows from the first")
	}
	if len(res.Plan.Products) != 1 || len(res.Plan.Products[0].Variants) != 3 {
		t.Fatalf("products = %+v", res.Plan.Products)
	}
	skus := []string{}
	for _, v := range res.Plan.Products[0].Variants {
		skus = append(skus, v.SKU)
	}
	if !reflect.DeepEqual(skus, []string{"shirt-1", "shirt-2", "shirt-3"}) {
		t.Errorf("SKUs made from the product code = %v", skus)
	}
	if res.Sources["shirt"] != (Source{File: "products_export.csv", Sheet: "products_export", Row: 2}) {
		t.Errorf("source = %+v", res.Sources["shirt"])
	}
	if !reflect.DeepEqual(res.Notes, []string{"Merged Shirt and Shirts", "3 SKUs were missing; we made them from the product code"}) {
		t.Errorf("notes = %q", res.Notes)
	}
	if res.Usage.InputTokens != 200 {
		t.Errorf("usage = %+v", res.Usage)
	}
}

// The model may only copy values; a price, SKU or quantity not in its source row is not imported.
func TestMapRejectsInventedPrice(t *testing.T) {
	files := shopify(2)
	out := `{"categories":[{"code":"shirts","name":"Shirts","parent":"","description":""}],"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"shirts","status":"active","tags":[],"variants":[` +
		variant("", "49.00", "S", 2) + `,` + variant("FAKE-SKU", "59.00", "M", 3) + `]}],"warehouses":[{"name":"Main","line1":"1 St","line2":"","city":"Sydney","region":"NSW","postcode":"2000","country":"AU","contact":"","phone":""}],` +
		`"stock":[{"sku":"shirt-1","warehouse":"Main","qty":40,"sheet":"S1","row":2}],"discounts":[],"return_policy":"","notes":[],"not_imported":[]}`
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, files, Store{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The invented price is never kept: the row stays, price blank, for the seller to fill in.
	if v := res.Plan.Products[0].Variants; len(v) != 1 || v[0].Price != "" {
		t.Errorf("want one variant with a blank price, got %+v", v)
	}
	if len(res.Plan.Stock) != 0 {
		t.Errorf("kept a quantity that is not in the row: %+v", res.Plan.Stock)
	}
	text := strings.Join(res.Notes, "|") + "|"
	for _, s := range res.NotImported {
		text += s.What + ": " + s.Reason + "|"
	}
	for _, want := range []string{"price 49.00 is not in", "SKU FAKE-SKU is not in", "quantity 40 is not in"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
}

func TestMatchPhotos(t *testing.T) {
	plan := planWith(
		prod("blue-shirt", "Blue Linen Shirt", "BS-M", "BS-L"),
		prod("belt", "Leather belt", "LB-001"),
	)
	got, unmatched := MatchPhotos([]string{
		"images/blue-shirt/2.jpg",
		"images/blue-shirt/1.jpg",
		"images/Blue Linen Shirt (3).png",
		"images/blue-shirt-back.webp",
		"images/LB-001.jpg",
		"images/belt_10.jpg",
		"images/belt_9.jpg",
		"images/random.jpg",
		"data/products.csv",
	}, plan)
	want := map[string][]string{
		"blue-shirt": {"images/blue-shirt/1.jpg", "images/blue-shirt/2.jpg", "images/Blue Linen Shirt (3).png", "images/blue-shirt-back.webp"},
		"belt":       {"images/LB-001.jpg", "images/belt_9.jpg", "images/belt_10.jpg"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("matched\n got %v\nwant %v", got, want)
	}
	if !reflect.DeepEqual(unmatched, []string{"images/random.jpg"}) {
		t.Errorf("unmatched = %v", unmatched)
	}
}

// Gemini names rows by sheet or file name rather than the S1 label; both point at the same rows.
func TestMapAcceptsSheetOrFileNameForLabel(t *testing.T) {
	v := func(sheet string, row int) string {
		return strings.Replace(variant("", "59.00", "S", row), `"sheet":"S1"`, `"sheet":"`+sheet+`"`, 1)
	}
	out := `{"categories":[],"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"","status":"active","tags":[],"variants":[` +
		v("products_export", 2) + `,` + v("Products_Export.csv", 3) + `,` + v(" s1 ", 4) + `]}],"warehouses":[],` +
		`"stock":[{"sku":"","warehouse":"Main warehouse","qty":4,"sheet":"products_export","row":2}],"discounts":[],"return_policy":"","notes":[],"not_imported":[]}`
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, shopify(3), Store{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(res.Plan.Products[0].Variants); n != 3 || len(res.NotImported) != 0 {
		t.Fatalf("variants = %d, not imported = %+v; want all 3 rows kept", n, res.NotImported)
	}
	if len(res.Plan.Stock) != 1 {
		t.Errorf("stock = %+v, want the line for row 2", res.Plan.Stock)
	}
}

// A row on an unknown sheet is not imported; a product left with no rows moves to not imported too.
func TestMapRejectsUnknownSheet(t *testing.T) {
	out := `{"categories":[],"products":[{"code":"x","title":"X","description":"","category":"","status":"active","tags":[],"variants":[{"sku":"","price":"1","compare_at":"","cost":"","weight_grams":0,"barcode":"","option1_name":"","option1_value":"","option2_name":"","option2_value":"","sheet":"S9","row":99}]}],"warehouses":[],"stock":[],"discounts":[],"return_policy":"","notes":[],"not_imported":[]}`
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, shopify(1), Store{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res.Plan)
	if len(res.Plan.Products) != 0 || strings.Contains(string(b), "null") {
		t.Errorf("plan = %s, want no products and no null lists", b)
	}
	if len(res.NotImported) != 2 || !strings.Contains(res.NotImported[1].What, "X") {
		t.Errorf("not imported = %+v, want the row and then the product", res.NotImported)
	}
}

// A blank cell under an option column ("Colour / size" with no value) is no option at all.
func TestMapDropsOptionWithNoValue(t *testing.T) {
	blank := strings.Replace(variant("", "59.00", "", 2), `"option1_name":"Size"`, `"option1_name":"Colour / size"`, 1)
	out := `{"categories":[],"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"","status":"active","tags":[],"variants":[` + blank + `]}],` + empty + `}`
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, shopify(1), Store{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v := res.Plan.Products[0].Variants[0]; v.Opt1 != "" || v.Val1 != "" {
		t.Errorf("option = %q/%q, want both empty", v.Opt1, v.Val1)
	}
}

// Stock naming a warehouse the answer did not list gets that warehouse, with the store's country and no address
// for the seller to fill in on the check step; an address is never invented.
func TestMapAddsWarehouseNamedByStock(t *testing.T) {
	out := `{"categories":[],"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"","status":"active","tags":[],"variants":[` + variant("", "59.00", "S", 2) + `]}],"warehouses":[],` +
		`"stock":[{"sku":"","warehouse":"Main warehouse","qty":4,"sheet":"S1","row":2}],"discounts":[],"return_policy":"","notes":[],"not_imported":[]}`
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, shopify(1), Store{Country: "BE"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []onboard.Warehouse{{Name: "Main warehouse", Country: "BE"}}
	if !reflect.DeepEqual(res.Plan.Warehouses, want) || len(res.Plan.Stock) != 1 {
		t.Errorf("warehouses = %+v, stock = %+v; want %+v and the stock line kept", res.Plan.Warehouses, res.Plan.Stock, want)
	}
}

// With a warehouse in the store, stock the files give no address for goes there, and a
// category name used as a code becomes the code.
func TestMapUsesTheStoreWarehouseAndCategoryCodes(t *testing.T) {
	out := `{"categories":[{"code":"shirts","name":"Shirts","parent":"","description":""}],"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"Shirts","status":"active","tags":[],"variants":[` + variant("", "59.00", "S", 2) + `]}],"warehouses":[],` +
		`"stock":[{"sku":"","warehouse":"Main warehouse","qty":4,"sheet":"S1","row":2}],"discounts":[],"return_policy":"","notes":[],"not_imported":[]}`
	shop := onboard.Warehouse{Name: "Gent shop", Line1: "Veldstraat 1", City: "Gent", Postcode: "9000", Country: "BE", Phone: "1"}
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, shopify(1), Store{Country: "BE", Warehouses: []onboard.Warehouse{shop}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Plan.Warehouses, []onboard.Warehouse{shop}) || res.Plan.Stock[0].Warehouse != "Gent shop" {
		t.Errorf("warehouses = %+v, stock = %+v", res.Plan.Warehouses, res.Plan.Stock)
	}
	if res.Plan.Products[0].Category != "shirts" {
		t.Errorf("category = %q, want the code", res.Plan.Products[0].Category)
	}
}

// The model sometimes repeats the warehouse name as its address; that is no address.
func TestMapClearsAddressThatIsTheName(t *testing.T) {
	out := `{"categories":[],"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"","status":"active","tags":[],"variants":[` + variant("", "59.00", "S", 2) + `]}],` +
		`"warehouses":[{"name":"Main warehouse","line1":" main warehouse ","line2":"","city":"","region":"","postcode":"","country":"BE","contact":"","phone":""}],` +
		`"stock":[],"discounts":[],"return_policy":"","notes":[],"not_imported":[]}`
	res, err := Map(context.Background(), &fakeAI{answers: []string{out}}, shopify(1), Store{Country: "BE"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Plan.Warehouses[0].Line1; got != "" {
		t.Errorf("line1 = %q, want it cleared", got)
	}
}

// cutAI cuts off any answer for a part with more than max data rows, like the gateway's output cap.
type cutAI struct {
	fakeAI
	max int
}

func (c *cutAI) JSON(ctx context.Context, sys, user, name string, schema map[string]any, out any) (aigateway.Usage, error) {
	if len(regexp.MustCompile(`(?m)^\d+\t`).FindAllString(user, -1)) > c.max {
		c.prompts = append(c.prompts, user)
		return aigateway.Usage{InputTokens: 100, OutputTokens: 4096}, aigateway.ErrCutOff
	}
	return c.fakeAI.JSON(ctx, sys, user, name, schema, out)
}

func TestMapSplitsAPartWhoseAnswerIsCutOff(t *testing.T) {
	half := func(a, b string, ra, rb int) string {
		return `{"products":[{"code":"shirt","title":"Linen shirt","description":"","category":"","status":"active","tags":[],"variants":[` +
			variant("", "59.00", a, ra) + `,` + variant("", "59.00", b, rb) + `]}],` + empty + `}`
	}
	ai := &cutAI{fakeAI: fakeAI{answers: []string{half("S", "M", 2, 3), half("L", "S", 4, 5)}}, max: 2}
	var seen []string
	res, err := Map(context.Background(), ai, shopify(4), Store{}, func(part, parts int) { seen = append(seen, itoa(part)+"/"+itoa(parts)) })
	if err != nil {
		t.Fatalf("a cut-off part must be split and retried, got %v", err)
	}
	if len(ai.prompts) != 3 {
		t.Fatalf("calls = %d, want 3 (the cut-off one, then two halves)", len(ai.prompts))
	}
	if len(res.Plan.Products) != 1 || len(res.Plan.Products[0].Variants) != 4 {
		t.Fatalf("want 1 product with 4 variants, got %+v", res.Plan.Products)
	}
	if res.Usage.OutputTokens != 4096+50+50 {
		t.Errorf("the cut-off call's tokens are paid for and must be counted: %d", res.Usage.OutputTokens)
	}
	if !reflect.DeepEqual(seen, []string{"1/1", "2/3", "3/3"}) {
		t.Errorf("progress = %v", seen)
	}
}

func TestMapGivesUpWhenOneRowIsCutOff(t *testing.T) {
	_, err := Map(context.Background(), &cutAI{max: 0}, shopify(2), Store{}, nil)
	if !errors.Is(err, aigateway.ErrBadOutput) {
		t.Fatalf("one row that cannot fit is unusable output, got %v", err)
	}
}
