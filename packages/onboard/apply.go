package onboard

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Caller performs store API calls for Apply. rel is relative to the store's API base
// (e.g. "warehouses", "products/<id>/variants/<id>"); retries are the Caller's job.
type Caller interface {
	Call(ctx context.Context, method, rel string, body any) (json.RawMessage, error)
	UploadProductImage(ctx context.Context, productID, filename string, data []byte, contentType string, position int) error
	UploadBrandingAsset(ctx context.Context, kind, filename string, data []byte, contentType string) (string, error)
}

// Options control an Apply run. Images nil means no images folder was given.
type Options struct {
	Images fs.FS
	DryRun bool
	// PauseDiscounts creates discount codes disabled, so codes read by AI never go live unchecked.
	PauseDiscounts bool
}

// Report is the outcome of an Apply run.
type Report struct {
	DryRun   bool
	Steps    []*StepResult
	Failed   int
	Warnings []Issue
}

type StepResult struct {
	Step     string   `json:"step"`
	Created  int      `json:"created"`
	Existing int      `json:"already_there"`
	Skipped  []string `json:"skipped,omitempty"`
	Failed   []string `json:"failed,omitempty"`
}

type applier struct {
	ctx            context.Context
	c              Caller
	images         fs.FS
	dry            bool
	pauseDiscounts bool
	plan           *Plan
	steps          []*StepResult
	mu             sync.Mutex
	skuProduct     map[string]string
	// keptSKUs are plan SKUs of products already in the store, which are kept as they were.
	keptSKUs map[string]bool
}

func (a *applier) step(name string) *StepResult {
	r := &StepResult{Step: name}
	a.steps = append(a.steps, r)
	return r
}

func (a *applier) call(method, rel string, body any) (json.RawMessage, error) {
	return a.c.Call(a.ctx, method, rel, body)
}

type listing struct {
	Data []json.RawMessage `json:"data"`
	Meta struct {
		TotalPages int `json:"total_pages"`
	} `json:"meta"`
	Total   int `json:"total"`
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
}

// listAll walks a paged or unpaged list endpoint.
func (a *applier) listAll(rel string, paged string) ([]json.RawMessage, error) {
	var all []json.RawMessage
	for page := 1; page <= 200; page++ {
		path := rel
		if paged != "" {
			path += "?page=" + strconv.Itoa(page) + "&" + paged + "=100"
		}
		raw, err := a.call("GET", path, nil)
		if err != nil {
			return nil, err
		}
		var l listing
		if json.Unmarshal(raw, &l) != nil {
			return nil, &Error{Code: "invalid_response", Message: "unexpected list response from " + rel}
		}
		all = append(all, l.Data...)
		if paged == "" || len(l.Data) < 100 {
			break
		}
	}
	return all, nil
}

type idName struct {
	ID, Name, Slug, Handle, Code string
}

func decodeAll[T any](rows []json.RawMessage) []T {
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		var v T
		if json.Unmarshal(r, &v) == nil {
			out = append(out, v)
		}
	}
	return out
}

func idOf(raw []byte) string {
	var v struct {
		ID   string `json:"id"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &v)
	if v.ID != "" {
		return v.ID
	}
	return v.Data.ID
}

// Apply creates what the plan describes, in order: warehouses, categories, products (with
// images), stock, discounts, then return policy and storefront settings in one branding update.
// Anything already in the store is skipped, so a re-run only adds what is missing.
func Apply(ctx context.Context, c Caller, p *Plan, opt Options) Report {
	a := &applier{ctx: ctx, c: c, images: opt.Images, dry: opt.DryRun, pauseDiscounts: opt.PauseDiscounts, plan: p}
	whIDs := a.warehouses()
	catIDs := a.categories()
	skuIDs := a.products(catIDs)
	a.stock(whIDs, skuIDs)
	a.discounts(catIDs)
	a.storefront()
	failures := 0
	for _, s := range a.steps {
		failures += len(s.Failed)
	}
	return Report{DryRun: a.dry, Steps: a.steps, Failed: failures, Warnings: p.Warnings}
}

func (a *applier) warehouses() map[string]string {
	res := a.step("warehouses")
	ids := map[string]string{}
	if len(a.plan.Warehouses) == 0 {
		return ids
	}
	rows, err := a.listAll("warehouses", "")
	if err != nil {
		res.Failed = append(res.Failed, "cannot list warehouses: "+err.Error())
		return ids
	}
	for _, w := range decodeAll[idName](rows) {
		ids[strings.ToLower(w.Name)] = w.ID
	}
	for _, w := range a.plan.Warehouses {
		if _, ok := ids[strings.ToLower(w.Name)]; ok {
			res.Existing++
			continue
		}
		if a.dry {
			res.Created++
			continue
		}
		raw, err := a.call("POST", "warehouses", map[string]string{"name": w.Name, "line1": w.Line1, "line2": w.Line2, "city": w.City, "region": w.Region,
			"postal_code": w.Postcode, "country_code": w.Country, "contact_person": w.Contact, "phone": w.Phone})
		if err != nil {
			res.Failed = append(res.Failed, w.Name+": "+err.Error())
			continue
		}
		ids[strings.ToLower(w.Name)] = idOf(raw)
		res.Created++
	}
	return ids
}

func (a *applier) categories() map[string]string {
	res := a.step("categories")
	ids := map[string]string{}
	if len(a.plan.Categories) == 0 {
		return ids
	}
	rows, err := a.listAll("categories", "")
	if err != nil {
		res.Failed = append(res.Failed, "cannot list categories: "+err.Error())
		return ids
	}
	byName := map[string]string{}
	for _, c := range decodeAll[idName](rows) {
		ids[c.Slug] = c.ID
		byName[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
	}
	for _, c := range categoryOrder(a.plan.Categories) {
		if _, ok := ids[c.Code]; ok {
			res.Existing++
			continue
		}
		// Same name under another code (AI wrote "scarfs" for the store's "scarves"): reuse it, never a second "Scarves".
		if id, ok := byName[strings.ToLower(strings.TrimSpace(c.Name))]; ok {
			ids[c.Code] = id
			res.Existing++
			continue
		}
		if a.dry {
			ids[c.Code] = "(new)"
			res.Created++
			continue
		}
		body := map[string]any{"name": c.Name, "slug": c.Code}
		if c.Description != "" {
			body["description"] = c.Description
		}
		if c.Parent != "" {
			if pid := ids[c.Parent]; pid != "" && pid != "(new)" {
				body["parent_id"] = pid
			} else {
				res.Failed = append(res.Failed, c.Code+": parent category was not created")
				continue
			}
		}
		raw, err := a.call("POST", "categories", body)
		if err != nil {
			res.Failed = append(res.Failed, c.Code+": "+err.Error())
			continue
		}
		ids[c.Code] = idOf(raw)
		res.Created++
		if c.Image != "" {
			res.Skipped = append(res.Skipped, c.Code+": category image not uploaded (no category image upload in the CLI yet); add images/categories/"+c.Image+" in the admin")
		}
	}
	return ids
}

type existingProduct struct {
	ID       string `json:"id"`
	Handle   string `json:"handle"`
	Media    []any  `json:"media"`
	Variants []struct {
		ID  string `json:"id"`
		SKU string `json:"sku"`
	} `json:"variants"`
}

func (a *applier) products(catIDs map[string]string) map[string]string {
	res := a.step("products")
	skuIDs := map[string]string{}
	if len(a.plan.Products) == 0 {
		return skuIDs
	}
	rows, err := a.listAll("products", "page_size")
	if err != nil {
		res.Failed = append(res.Failed, "cannot list products: "+err.Error())
		return skuIDs
	}
	have := map[string]existingProduct{}
	for _, p := range decodeAll[existingProduct](rows) {
		have[p.Handle] = p
		for _, v := range p.Variants {
			skuIDs[v.SKU] = v.ID
		}
	}
	type job struct {
		productID, code string
	}
	var jobs []job
	for _, p := range a.plan.Products {
		if _, ok := have[p.Code]; ok {
			res.Existing++
			a.keep(res, p, skuIDs)
			continue
		}
		if a.dry {
			res.Created++
			continue
		}
		raw, err := a.call("POST", "products", productBody(p, catIDs[p.Category]))
		if err != nil {
			res.Failed = append(res.Failed, p.Code+": "+err.Error())
			continue
		}
		var created existingProduct
		if json.Unmarshal(raw, &created) != nil || created.ID == "" {
			res.Failed = append(res.Failed, p.Code+": product was created but its ID could not be read")
			continue
		}
		for _, v := range created.Variants {
			skuIDs[v.SKU] = v.ID
		}
		res.Created++
		jobs = append(jobs, job{created.ID, p.Code})
	}

	var wg sync.WaitGroup
	queue := make(chan job)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				a.productImages(res, j.productID, j.code)
			}
		}()
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	wg.Wait()
	sort.Strings(res.Failed)
	return skuIDs
}

func productBody(p Product, categoryID string) map[string]any {
	body := map[string]any{"handle": p.Code, "title": p.Title, "status": p.Status}
	if p.Description != "" {
		body["description"] = p.Description
	}
	if len(p.Tags) > 0 {
		body["tags"] = p.Tags
	}
	if categoryID != "" {
		body["primary_category_id"] = categoryID
		body["category_ids"] = []string{categoryID}
	}
	first := p.Variants[0]
	var options []map[string]any
	for n, name := range []string{first.Opt1, first.Opt2} {
		if name == "" {
			continue
		}
		var values []string
		seen := map[string]bool{}
		for _, v := range p.Variants {
			val := v.Val1
			if n == 1 {
				val = v.Val2
			}
			if !seen[val] {
				seen[val] = true
				values = append(values, val)
			}
		}
		options = append(options, map[string]any{"name": name, "values": values})
	}
	if len(options) > 0 {
		body["options"] = options
	}
	variants := make([]map[string]any, 0, len(p.Variants))
	for i, v := range p.Variants {
		item := map[string]any{"sku": v.SKU, "price": json.Number(v.Price), "inventory_quantity": 0, "position": i}
		if v.Compare != "" {
			item["compare_at_price"] = json.Number(v.Compare)
		}
		if v.Cost != "" {
			item["cost_price"] = json.Number(v.Cost)
		}
		if v.Weight > 0 {
			item["weight_grams"] = v.Weight
		}
		if v.Barcode != "" {
			item["barcode"] = v.Barcode
		}
		var refs []map[string]string
		if v.Opt1 != "" {
			refs = append(refs, map[string]string{"option_name": v.Opt1, "value": v.Val1})
		}
		if v.Opt2 != "" {
			refs = append(refs, map[string]string{"option_name": v.Opt2, "value": v.Val2})
		}
		item["option_values"] = refs
		variants = append(variants, item)
	}
	body["variants"] = variants
	return body
}

func (a *applier) productImages(res *StepResult, productID, code string) {
	for pos, name := range ProductImageFiles(a.images, code) {
		data, contentType, err := readImage(a.images, path.Join("products", code, name))
		if err == nil {
			err = a.c.UploadProductImage(a.ctx, productID, name, data, contentType, pos)
		}
		if err != nil {
			a.mu.Lock()
			res.Failed = append(res.Failed, "image "+code+"/"+name+": "+err.Error())
			a.mu.Unlock()
		}
	}
}

func (a *applier) stock(whIDs, skuIDs map[string]string) {
	res := a.step("stock")
	bySKU := map[string]map[string]int{}
	order := []string{}
	for _, s := range a.plan.Stock {
		wid := whIDs[strings.ToLower(s.Warehouse)]
		if a.dry {
			res.Created++
			continue
		}
		if skuIDs[s.SKU] == "" && a.keptSKUs[s.SKU] {
			continue // reported on the products step
		}
		if wid == "" || skuIDs[s.SKU] == "" {
			res.Failed = append(res.Failed, s.SKU+" at "+s.Warehouse+": SKU or warehouse is not in the store")
			continue
		}
		if bySKU[s.SKU] == nil {
			bySKU[s.SKU] = map[string]int{}
			order = append(order, s.SKU)
		}
		bySKU[s.SKU][wid] = s.Qty
	}
	for _, sku := range order {
		if _, err := a.call("PATCH", "products/"+url.PathEscape(a.productOf(sku, skuIDs))+"/variants/"+url.PathEscape(skuIDs[sku]), map[string]any{"inventory_by_location": bySKU[sku]}); err != nil {
			res.Failed = append(res.Failed, sku+": "+err.Error())
			continue
		}
		res.Created += len(bySKU[sku])
	}
}

// keep notes what a product already in the store does not get from the file: new sizes and photos.
func (a *applier) keep(res *StepResult, p Product, skuIDs map[string]string) {
	var missing []string
	for _, v := range p.Variants {
		if v.SKU != "" && skuIDs[v.SKU] == "" {
			missing = append(missing, v.SKU)
			if a.keptSKUs == nil {
				a.keptSKUs = map[string]bool{}
			}
			a.keptSKUs[v.SKU] = true
		}
	}
	if len(missing) > 0 {
		res.Skipped = append(res.Skipped, p.Title+": already in your store and kept as it was, so "+strings.Join(missing, ", ")+" and their stock were not added; add them in Products")
	}
	if len(ProductImageFiles(a.images, p.Code)) > 0 {
		res.Skipped = append(res.Skipped, p.Title+": already in your store, so its photos from your files were not added")
	}
}

// productOf finds the product ID owning a SKU; the variant route needs both.
func (a *applier) productOf(sku string, skuIDs map[string]string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.skuProduct == nil {
		a.skuProduct = map[string]string{}
		rows, err := a.listAll("products", "page_size")
		if err == nil {
			for _, p := range decodeAll[existingProduct](rows) {
				for _, v := range p.Variants {
					a.skuProduct[v.SKU] = p.ID
				}
			}
		}
	}
	return a.skuProduct[sku]
}

func (a *applier) discounts(catIDs map[string]string) {
	res := a.step("discounts")
	if len(a.plan.Discounts) == 0 {
		return
	}
	rows, err := a.listAll("coupons", "per_page")
	if err != nil {
		res.Failed = append(res.Failed, "cannot list discounts: "+err.Error())
		return
	}
	have := map[string]bool{}
	for _, c := range decodeAll[idName](rows) {
		have[strings.ToUpper(c.Code)] = true
	}
	var productIDs map[string]string
	for _, d := range a.plan.Discounts {
		if have[d.Code] {
			res.Existing++
			continue
		}
		if a.dry {
			res.Created++
			continue
		}
		body := map[string]any{"code": d.Code, "title": d.Code, "type": strings.ReplaceAll(d.Type, " ", "_"), "value": json.Number(d.Value), "target_type": "all"}
		switch d.Applies {
		case "category":
			body["target_type"], body["target_ids"] = "categories", []string{catIDs[d.Target]}
		case "product":
			if productIDs == nil {
				productIDs = a.productIDs()
			}
			body["target_type"], body["target_ids"] = "products", []string{productIDs[d.Target]}
		}
		if d.MinPurchase != "" && d.MinPurchase != "0" {
			body["min_purchase"] = json.Number(d.MinPurchase)
		}
		if d.Limit > 0 {
			body["usage_limit"] = d.Limit
		}
		// Whole days in the store's timezone; the coupon API resolves them.
		if d.Starts != "" {
			body["starts_on"] = d.Starts
		}
		if d.Ends != "" {
			body["ends_on"] = d.Ends
		}
		if a.pauseDiscounts {
			body["status"] = "disabled"
		}
		if _, err := a.call("POST", "coupons", body); err != nil {
			res.Failed = append(res.Failed, d.Code+": "+err.Error())
			continue
		}
		res.Created++
	}
}

func (a *applier) productIDs() map[string]string {
	ids := map[string]string{}
	rows, err := a.listAll("products", "page_size")
	if err == nil {
		for _, p := range decodeAll[existingProduct](rows) {
			ids[p.Handle] = p.ID
		}
	}
	return ids
}

var brandingKinds = map[string]string{"logo_url": "logo", "favicon_url": "favicon", "hero.image_url": "hero", "hero.aside_image_url": "aside"}

func (a *applier) storefront() {
	res := a.step("storefront")
	body := map[string]any{}
	hero := map[string]any{}
	if a.plan.Policy != "" {
		body["return_policy"] = a.plan.Policy
	}
	for _, s := range a.plan.Storefront {
		value := any(s.Value)
		if s.Kind == "yesno" {
			value = s.Value == "yes"
		}
		if s.Kind == "file" {
			file := a.imagePath(s.Field, s.Value)
			if a.images == nil || file == "" {
				res.Skipped = append(res.Skipped, s.Field+": image file not found under the images folder ("+s.Value+")")
				continue
			}
			if a.dry {
				res.Created++
				continue
			}
			public, err := a.uploadBranding(brandingKinds[s.Field], file)
			if err != nil {
				res.Failed = append(res.Failed, s.Field+": "+err.Error())
				continue
			}
			value = public
		}
		if strings.HasPrefix(s.Field, "hero.") {
			hero[strings.TrimPrefix(s.Field, "hero.")] = value
		} else {
			body[s.Field] = value
		}
	}
	if len(hero) > 0 {
		merged, err := a.mergeHero(hero)
		if err != nil {
			res.Failed = append(res.Failed, "hero banner: "+err.Error())
		} else {
			body["homepage_content"] = merged
		}
	}
	if len(body) == 0 || a.dry {
		if a.dry && len(body) > 0 {
			res.Created = len(body)
		}
		return
	}
	if _, err := a.call("PUT", "branding", body); err != nil {
		res.Failed = append(res.Failed, "saving storefront settings: "+err.Error())
		return
	}
	res.Created = len(body)
}

// imagePath finds a Storefront file value under the images folder; values that leave it are ignored.
func (a *applier) imagePath(field, value string) string {
	if a.images == nil {
		return ""
	}
	rel := path.Clean(strings.ReplaceAll(value, "\\", "/"))
	if !fs.ValidPath(rel) {
		return ""
	}
	for _, candidate := range []string{rel, path.Join("brand", rel), path.Join("storefront", rel)} {
		if info, err := fs.Stat(a.images, candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return ""
}

// mergeHero keeps the store's existing homepage content and replaces only the hero fields given.
func (a *applier) mergeHero(hero map[string]any) (json.RawMessage, error) {
	raw, err := a.call("GET", "branding", nil)
	if err != nil {
		return nil, err
	}
	var current struct {
		Data struct {
			Home json.RawMessage `json:"homepage_content"`
		} `json:"data"`
		Home json.RawMessage `json:"homepage_content"`
	}
	_ = json.Unmarshal(raw, &current)
	existing := current.Home
	if len(existing) == 0 {
		existing = current.Data.Home
	}
	content := map[string]json.RawMessage{}
	if len(existing) > 0 && string(existing) != "null" {
		if err := json.Unmarshal(existing, &content); err != nil {
			return nil, &Error{Code: "invalid_response", Message: "existing homepage content is unreadable"}
		}
	}
	merged := map[string]json.RawMessage{}
	if h, ok := content["hero"]; ok {
		_ = json.Unmarshal(h, &merged)
	}
	for k, v := range hero {
		b, _ := json.Marshal(v)
		merged[k] = b
	}
	content["hero"], _ = json.Marshal(merged)
	return json.Marshal(content)
}

func (a *applier) uploadBranding(kind, file string) (string, error) {
	data, contentType, err := readImage(a.images, file)
	if err != nil {
		return "", err
	}
	return a.c.UploadBrandingAsset(a.ctx, kind, path.Base(file), data, contentType)
}
