package onboard

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Issue struct {
	Sheet   string `json:"sheet"`
	Row     int    `json:"row,omitempty"`
	Message string `json:"message"`
	// Ref names the item (product code, SKU, warehouse, discount or category code) when known.
	Ref string `json:"ref,omitempty"`
}

type Category struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Parent      string `json:"parent,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
}

type Variant struct {
	SKU     string `json:"sku"`
	Barcode string `json:"barcode,omitempty"`
	Price   string `json:"price"`
	Compare string `json:"compare_at,omitempty"`
	Cost    string `json:"cost,omitempty"`
	Weight  int    `json:"weight_grams,omitempty"`
	Opt1    string `json:"option1_name,omitempty"`
	Val1    string `json:"option1_value,omitempty"`
	Opt2    string `json:"option2_name,omitempty"`
	Val2    string `json:"option2_value,omitempty"`
}

type Product struct {
	Code        string    `json:"code"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Category    string    `json:"category,omitempty"`
	Status      string    `json:"status,omitempty"`
	Tags        []string  `json:"tags,omitempty"`
	Variants    []Variant `json:"variants"`
}

type Warehouse struct {
	Name     string `json:"name"`
	Line1    string `json:"line1"`
	Line2    string `json:"line2,omitempty"`
	City     string `json:"city"`
	Region   string `json:"region,omitempty"`
	Postcode string `json:"postcode,omitempty"`
	Country  string `json:"country"`
	Contact  string `json:"contact,omitempty"`
	Phone    string `json:"phone,omitempty"`
}

type StockLine struct {
	SKU       string `json:"sku"`
	Warehouse string `json:"warehouse"`
	Qty       int    `json:"qty"`
}

type Discount struct {
	Code        string `json:"code"`
	Type        string `json:"type"`
	Applies     string `json:"applies"`
	Target      string `json:"target,omitempty"`
	Value       string `json:"value"`
	MinPurchase string `json:"min_purchase,omitempty"`
	Starts      string `json:"starts,omitempty"`
	Ends        string `json:"ends,omitempty"`
	Limit       int    `json:"limit,omitempty"`
}

type StorefrontSetting struct {
	Field string `json:"field"`
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Plan is everything a workbook (or, later, an AI mapping) asks to create in a store.
type Plan struct {
	Categories []Category          `json:"categories"`
	Products   []Product           `json:"products"`
	Warehouses []Warehouse         `json:"warehouses"`
	Stock      []StockLine         `json:"stock"`
	Discounts  []Discount          `json:"discounts"`
	Policy     string              `json:"policy,omitempty"`
	Storefront []StorefrontSetting `json:"storefront,omitempty"`
	Issues     []Issue             `json:"issues,omitempty"`
	Warnings   []Issue             `json:"warnings,omitempty"`
}

// Counts summarises a plan for reports.
func (p *Plan) Counts() map[string]int {
	variants := 0
	for _, pr := range p.Products {
		variants += len(pr.Variants)
	}
	return map[string]int{"categories": len(p.Categories), "products": len(p.Products), "variants": variants, "warehouses": len(p.Warehouses),
		"stock_rows": len(p.Stock), "discounts": len(p.Discounts), "storefront_settings": len(p.Storefront)}
}

var (
	codePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,198}$`)
	hexPattern  = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// table maps header names (without the required-field star) to column positions.
type table struct {
	name  string
	cols  map[string]int
	rows  [][]string
	first int
}

func newTable(wb *Workbook, sheet string, plan *Plan) *table {
	rows, ok := wb.sheets[sheet]
	if !ok || len(rows) == 0 {
		plan.Issues = append(plan.Issues, Issue{Sheet: sheet, Message: "tab is missing; use the Mark8ly template"})
		return nil
	}
	t := &table{name: sheet, cols: map[string]int{}, rows: rows}
	for i, h := range rows[0] {
		t.cols[strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(h), "*")))] = i
	}
	return t
}

func (t *table) get(row []string, header string) string {
	i, ok := t.cols[strings.ToLower(header)]
	if !ok || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func (t *table) need(plan *Plan, headers ...string) bool {
	ok := true
	for _, h := range headers {
		if _, found := t.cols[strings.ToLower(h)]; !found {
			plan.Issues = append(plan.Issues, Issue{Sheet: t.name, Message: fmt.Sprintf("column %q is missing; use the Mark8ly template", h)})
			ok = false
		}
	}
	return ok
}

func blank(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func parseMoney(s string) (string, bool) {
	if s == "" {
		return "", true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return "", false
	}
	return strconv.FormatFloat(f, 'f', -1, 64), true
}

func parseCount(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 || f != math.Trunc(f) || f > 1e9 {
		return 0, false
	}
	return int(f), true
}

// parseDay accepts ISO text or an Excel date serial.
func parseDay(s string) (string, bool) {
	if s == "" {
		return "", true
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.Format("2006-01-02"), true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 20000 && f < 80000 {
		return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(f)).Format("2006-01-02"), true
	}
	return "", false
}

func BuildPlan(wb *Workbook) *Plan {
	p := &Plan{}
	planCategories(wb, p)
	planProducts(wb, p)
	planWarehouses(wb, p)
	planStock(wb, p)
	planDiscounts(wb, p)
	planPolicies(wb, p)
	planStorefront(wb, p)
	CrossCheck(p)
	return p
}

func planCategories(wb *Workbook, p *Plan) {
	t := newTable(wb, "Categories", p)
	if t == nil || !t.need(p, "Category code", "Category name") {
		return
	}
	seen := map[string]bool{}
	for i, row := range t.rows[1:] {
		n := i + 2
		if blank(row) {
			continue
		}
		c := Category{Code: t.get(row, "Category code"), Name: t.get(row, "Category name"), Parent: t.get(row, "Parent category code"),
			Description: t.get(row, "Description"), Image: t.get(row, "Image file name")}
		switch {
		case !codePattern.MatchString(c.Code):
			p.Issues = append(p.Issues, Issue{Sheet: "Categories", Row: n, Message: "category code must be lower-case letters, numbers and dashes"})
		case c.Name == "" || len(c.Name) > 200:
			p.Issues = append(p.Issues, Issue{Sheet: "Categories", Row: n, Message: "category name is required (up to 200 characters)"})
		case seen[c.Code]:
			p.Issues = append(p.Issues, Issue{Sheet: "Categories", Row: n, Message: "duplicate category code " + c.Code})
		default:
			seen[c.Code] = true
			p.Categories = append(p.Categories, c)
		}
	}
}

func planProducts(wb *Workbook, p *Plan) {
	t := newTable(wb, "Products", p)
	if t == nil || !t.need(p, "Product code", "Product title", "Category", "Status", "SKU", "Price") {
		return
	}
	index := map[string]int{}
	skus := map[string]bool{}
	for i, row := range t.rows[1:] {
		n := i + 2
		if blank(row) {
			continue
		}
		code, sku := t.get(row, "Product code"), t.get(row, "SKU")
		price, okPrice := parseMoney(t.get(row, "Price"))
		compare, okCompare := parseMoney(t.get(row, "Compare-at price"))
		cost, okCost := parseMoney(t.get(row, "Cost per item"))
		weight, okWeight := parseCount(t.get(row, "Weight (grams)"))
		status := strings.ToLower(t.get(row, "Status"))
		switch {
		case !codePattern.MatchString(code):
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: n, Message: "product code must be lower-case letters, numbers and dashes"})
			continue
		case sku == "" || len(sku) > 100:
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: n, Message: "SKU is required (up to 100 characters)"})
			continue
		case skus[sku]:
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: n, Message: "duplicate SKU " + sku})
			continue
		case t.get(row, "Price") == "" || !okPrice:
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: n, Message: "price must be a number of 0 or more"})
			continue
		case !okCompare || !okCost || !okWeight:
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: n, Message: "compare-at price, cost and weight must be numbers of 0 or more"})
			continue
		case status != "active" && status != "draft":
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: n, Message: "status must be active or draft"})
			continue
		}
		skus[sku] = true
		v := Variant{SKU: sku, Barcode: t.get(row, "Barcode"), Price: price, Compare: compare, Cost: cost, Weight: weight,
			Opt1: t.get(row, "Option 1 name"), Val1: t.get(row, "Option 1 value"), Opt2: t.get(row, "Option 2 name"), Val2: t.get(row, "Option 2 value")}
		if (v.Opt1 == "") != (v.Val1 == "") || (v.Opt2 == "") != (v.Val2 == "") {
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: n, Message: "an option needs both a name and a value"})
			continue
		}
		at, seen := index[code]
		if !seen {
			var tags []string
			for _, tag := range strings.FieldsFunc(t.get(row, "Tags"), func(r rune) bool { return r == ';' || r == ',' }) {
				if tag = strings.TrimSpace(tag); tag != "" {
					tags = append(tags, tag)
				}
			}
			title := t.get(row, "Product title")
			if title == "" || len(title) > 300 {
				p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: n, Message: "product title is required (up to 300 characters)"})
				continue
			}
			p.Products = append(p.Products, Product{Code: code, Title: title, Description: t.get(row, "Description"), Category: t.get(row, "Category"), Status: status, Tags: tags})
			at = len(p.Products) - 1
			index[code] = at
		}
		p.Products[at].Variants = append(p.Products[at].Variants, v)
	}
	if anyValue(t, "Brand / vendor") {
		p.Warnings = append(p.Warnings, Issue{Sheet: "Products", Message: "Brand / vendor is not applied yet; set it in the admin"})
	}
}

func anyValue(t *table, header string) bool {
	for _, row := range t.rows[1:] {
		if t.get(row, header) != "" {
			return true
		}
	}
	return false
}

func planWarehouses(wb *Workbook, p *Plan) {
	t := newTable(wb, "Warehouses", p)
	if t == nil || !t.need(p, "Warehouse name", "Address line 1", "City", "Postcode", "Country code") {
		return
	}
	seen := map[string]bool{}
	for i, row := range t.rows[1:] {
		n := i + 2
		if blank(row) {
			continue
		}
		w := Warehouse{Name: t.get(row, "Warehouse name"), Line1: t.get(row, "Address line 1"), Line2: t.get(row, "Address line 2"), City: t.get(row, "City"),
			Region: t.get(row, "State / region"), Postcode: t.get(row, "Postcode"), Country: strings.ToUpper(t.get(row, "Country code")),
			Contact: t.get(row, "Contact name"), Phone: t.get(row, "Contact phone")}
		switch {
		case w.Name == "" || w.Line1 == "" || w.City == "" || w.Postcode == "" || w.Phone == "":
			p.Issues = append(p.Issues, Issue{Sheet: "Warehouses", Row: n, Message: missingWarehouseFields(w)})
		case len(w.Country) != 2:
			p.Issues = append(p.Issues, Issue{Sheet: "Warehouses", Row: n, Message: "country code must be two letters, e.g. AU"})
		case seen[strings.ToLower(w.Name)]:
			p.Issues = append(p.Issues, Issue{Sheet: "Warehouses", Row: n, Message: "duplicate warehouse name " + w.Name})
		default:
			seen[strings.ToLower(w.Name)] = true
			p.Warehouses = append(p.Warehouses, w)
		}
	}
}

func planStock(wb *Workbook, p *Plan) {
	t := newTable(wb, "Stock", p)
	if t == nil || !t.need(p, "SKU", "Warehouse", "Quantity on hand") {
		return
	}
	seen := map[string]bool{}
	for i, row := range t.rows[1:] {
		n := i + 2
		if blank(row) {
			continue
		}
		s := StockLine{SKU: t.get(row, "SKU"), Warehouse: t.get(row, "Warehouse")}
		qty, ok := parseCount(t.get(row, "Quantity on hand"))
		key := s.SKU + "\x00" + strings.ToLower(s.Warehouse)
		switch {
		case s.SKU == "" || s.Warehouse == "" || t.get(row, "Quantity on hand") == "":
			p.Issues = append(p.Issues, Issue{Sheet: "Stock", Row: n, Message: "SKU, warehouse and quantity are required"})
		case !ok:
			p.Issues = append(p.Issues, Issue{Sheet: "Stock", Row: n, Message: "quantity must be a whole number, 0 or more"})
		case seen[key]:
			p.Issues = append(p.Issues, Issue{Sheet: "Stock", Row: n, Message: "duplicate stock row for " + s.SKU + " at " + s.Warehouse})
		default:
			seen[key] = true
			s.Qty = qty
			p.Stock = append(p.Stock, s)
		}
	}
}

func planDiscounts(wb *Workbook, p *Plan) {
	t, ok := wb.sheets["Discounts"]
	if !ok || len(t) < 2 {
		return
	}
	tb := newTable(wb, "Discounts", p)
	if tb == nil || !tb.need(p, "Discount code", "Type", "Value", "Applies to") {
		return
	}
	seen := map[string]bool{}
	for i, row := range tb.rows[1:] {
		n := i + 2
		if blank(row) {
			continue
		}
		d := Discount{Code: strings.ToUpper(tb.get(row, "Discount code")), Type: strings.ToLower(tb.get(row, "Type")), Applies: strings.ToLower(tb.get(row, "Applies to")), Target: tb.get(row, "Category or product code")}
		value, okValue := parseMoney(tb.get(row, "Value"))
		minimum, okMin := parseMoney(tb.get(row, "Minimum purchase"))
		limit, okLimit := parseCount(tb.get(row, "Usage limit"))
		starts, okStart := parseDay(tb.get(row, "Starts on"))
		ends, okEnd := parseDay(tb.get(row, "Ends on"))
		d.Value, d.MinPurchase, d.Limit, d.Starts, d.Ends = value, minimum, limit, starts, ends
		switch {
		case d.Code == "" || len(d.Code) > 50:
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "discount code is required (up to 50 characters)"})
		case d.Type != "percentage" && d.Type != "fixed amount":
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "type must be percentage or fixed amount"})
		case tb.get(row, "Value") == "" || !okValue:
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "value must be a number of 0 or more"})
		case d.Type == "percentage" && value != "" && mustFloat(value) > 100:
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "a percentage discount cannot be more than 100"})
		case d.Applies != "everything" && d.Applies != "category" && d.Applies != "product":
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "applies to must be everything, category or product"})
		case d.Applies != "everything" && d.Target == "":
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "give the category or product code this discount applies to"})
		case !okMin || !okLimit:
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "minimum purchase and usage limit must be numbers of 0 or more"})
		case !okStart || !okEnd:
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "dates must look like 2027-01-31"})
		case starts != "" && ends != "" && ends < starts:
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "the end date is before the start date"})
		case seen[d.Code]:
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: n, Message: "duplicate discount code " + d.Code})
		default:
			seen[d.Code] = true
			p.Discounts = append(p.Discounts, d)
		}
	}
}

func mustFloat(s string) float64 { f, _ := strconv.ParseFloat(s, 64); return f }

func planPolicies(wb *Workbook, p *Plan) {
	rows := wb.sheets["Policies"]
	for i, row := range rows {
		if i == 0 || len(row) < 2 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(row[0]), "return policy") && strings.TrimSpace(row[1]) != "" {
			text := strings.TrimSpace(row[1])
			if len([]rune(text)) > 8000 {
				p.Issues = append(p.Issues, Issue{Sheet: "Policies", Row: i + 1, Message: "a policy can be up to 8,000 characters"})
				return
			}
			p.Policy = text
		}
	}
}

// storefrontKinds mirrors the Storefront tab; the field names are the API's.
var storefrontKinds = map[string]string{
	"logo_url": "file", "favicon_url": "file", "tagline": "text:200", "support_email": "text:255",
	"announcement_active": "yesno", "announcement_text": "text:300", "announcement_link": "url", "announcement_bg": "hex",
	"color_background": "hex", "color_text": "hex", "color_accent": "hex", "color_button_bg": "hex", "color_button_text": "hex",
	"heading_font":   "list:source-serif-4,playfair-display,lora,inter,source-sans-3,dm-sans",
	"body_font":      "list:source-serif-4,playfair-display,lora,inter,source-sans-3,dm-sans",
	"layout_variant": "list:classic-shop,editorial,minimal,hero-focus",
	"hero.enabled":   "yesno", "hero.image_url": "file", "hero.eyebrow": "text:80", "hero.heading": "text:200", "hero.subheading": "text:400",
	"hero.cta_label": "text:60", "hero.cta_url": "url", "hero.cta_secondary_label": "text:60", "hero.cta_secondary_url": "url",
	"hero.aside_image_url": "file", "hero.aside_image_alt": "text:200",
	"footer_tagline": "text:300", "footer_copyright": "text:200",
	"social_instagram": "url", "social_facebook": "url", "social_twitter": "url", "social_tiktok": "url", "social_youtube": "url",
	"seo_title_template": "text:200", "seo_default_description": "text:300", "seo_twitter_handle": "text:50",
	"seo_ai_policy": "list:allow,deny,training-only-denied",
}

func planStorefront(wb *Workbook, p *Plan) {
	rows := wb.sheets["Storefront"]
	for i, row := range rows {
		if i == 0 || len(row) < 5 {
			continue
		}
		field, value := strings.TrimSpace(row[4]), strings.TrimSpace(row[2])
		kind, known := storefrontKinds[field]
		if value == "" || !known {
			continue
		}
		n := i + 1
		bad := func(msg string) {
			p.Issues = append(p.Issues, Issue{Sheet: "Storefront", Row: n, Message: field + ": " + msg})
		}
		switch {
		case kind == "yesno":
			v := strings.ToLower(value)
			if v != "yes" && v != "no" {
				bad("use yes or no")
				continue
			}
			value = v
		case kind == "hex":
			if !hexPattern.MatchString(value) {
				bad("use a colour like #1F3D2B")
				continue
			}
		case kind == "url":
			if !strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "/") {
				bad("use a full https:// link or a path starting with /")
				continue
			}
		case strings.HasPrefix(kind, "text:"):
			max, _ := strconv.Atoi(kind[5:])
			if len([]rune(value)) > max {
				bad(fmt.Sprintf("up to %d characters", max))
				continue
			}
		case strings.HasPrefix(kind, "list:"):
			if !strings.Contains(","+kind[5:]+",", ","+value+",") {
				bad("pick one of " + kind[5:])
				continue
			}
		}
		p.Storefront = append(p.Storefront, StorefrontSetting{Field: field, Kind: kind, Value: value})
	}
}

func CrossCheck(p *Plan) {
	cats := map[string]bool{}
	for _, c := range p.Categories {
		cats[c.Code] = true
	}
	for _, c := range p.Categories {
		if c.Parent != "" && !cats[c.Parent] {
			p.Issues = append(p.Issues, Issue{Sheet: "Categories", Row: 0, Message: fmt.Sprintf("category %q has an unknown parent %q", c.Code, c.Parent)})
		}
		if c.Parent == c.Code {
			p.Issues = append(p.Issues, Issue{Sheet: "Categories", Row: 0, Message: fmt.Sprintf("category %q cannot be its own parent", c.Code)})
		}
	}
	if len(categoryOrder(p.Categories)) != len(p.Categories) {
		p.Issues = append(p.Issues, Issue{Sheet: "Categories", Row: 0, Message: "parent categories form a loop"})
	}
	prods := map[string]bool{}
	skus := map[string]bool{}
	for _, pr := range p.Products {
		prods[pr.Code] = true
		if !cats[pr.Category] {
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: 0, Message: fmt.Sprintf("product %q uses category %q, which is not in the Categories tab", pr.Code, pr.Category), Ref: pr.Code})
		}
		for _, v := range pr.Variants {
			skus[v.SKU] = true
		}
		if msg := optionProblem(pr); msg != "" {
			p.Issues = append(p.Issues, Issue{Sheet: "Products", Row: 0, Message: fmt.Sprintf("product %q: %s", pr.Code, msg), Ref: pr.Code})
		}
	}
	whs := map[string]bool{}
	for _, w := range p.Warehouses {
		whs[strings.ToLower(w.Name)] = true
	}
	for _, s := range p.Stock {
		if !skus[s.SKU] {
			p.Issues = append(p.Issues, Issue{Sheet: "Stock", Row: 0, Message: fmt.Sprintf("SKU %q is not in the Products tab", s.SKU)})
		}
		if !whs[strings.ToLower(s.Warehouse)] {
			p.Issues = append(p.Issues, Issue{Sheet: "Stock", Row: 0, Message: fmt.Sprintf("warehouse %q is not in the Warehouses tab", s.Warehouse)})
		}
	}
	for _, d := range p.Discounts {
		if d.Applies == "category" && !cats[d.Target] {
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: 0, Message: fmt.Sprintf("discount %q targets unknown category %q", d.Code, d.Target)})
		}
		if d.Applies == "product" && !prods[d.Target] {
			p.Issues = append(p.Issues, Issue{Sheet: "Discounts", Row: 0, Message: fmt.Sprintf("discount %q targets unknown product %q", d.Code, d.Target)})
		}
	}
	if len(p.Stock) > 0 && len(p.Warehouses) == 0 {
		p.Issues = append(p.Issues, Issue{Sheet: "Warehouses", Row: 0, Message: "add at least one warehouse to use the Stock tab"})
	}
	sort.SliceStable(p.Issues, func(i, j int) bool { return p.Issues[i].Sheet < p.Issues[j].Sheet })
}

// optionProblem checks a product's variants use the same options and no duplicate combinations.
func optionProblem(pr Product) string {
	first := pr.Variants[0]
	seen := map[string]bool{}
	for _, v := range pr.Variants {
		if v.Opt1 != first.Opt1 || v.Opt2 != first.Opt2 {
			return "every row of a product must use the same option names"
		}
		key := v.Val1 + "\x00" + v.Val2
		if seen[key] {
			return "two rows have the same option values"
		}
		seen[key] = true
	}
	return ""
}

// categoryOrder returns categories with parents before children.
func categoryOrder(cats []Category) []Category {
	done := map[string]bool{}
	var out []Category
	for len(out) < len(cats) {
		progressed := false
		for _, c := range cats {
			if done[c.Code] || (c.Parent != "" && !done[c.Parent]) {
				continue
			}
			done[c.Code] = true
			out = append(out, c)
			progressed = true
		}
		if !progressed {
			break
		}
	}
	return out
}

// missingWarehouseFields names every empty required field at once, so the seller fixes them in one go.
func missingWarehouseFields(w Warehouse) string {
	var miss []string
	for _, f := range []struct{ name, v string }{{"name", w.Name}, {"address line 1", w.Line1}, {"city", w.City}, {"postcode", w.Postcode}, {"contact phone", w.Phone}} {
		if f.v == "" {
			miss = append(miss, f.name)
		}
	}
	msg := miss[0] + " is required"
	if len(miss) > 1 {
		msg = strings.Join(miss[:len(miss)-1], ", ") + " and " + miss[len(miss)-1] + " are required"
	}
	if w.Phone == "" {
		msg += "; carriers need the phone to quote and book"
	}
	return msg
}
