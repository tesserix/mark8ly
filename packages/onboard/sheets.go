package onboard

import (
	"bytes"
	"encoding/csv"
	"path"
	"strconv"
	"strings"
)

// Sheets returns every sheet as header + rows, as read.
func (w *Workbook) Sheets() map[string][][]string { return w.sheets }

// ReadSheets reads a seller's .csv or .xlsx file into sheets of header + rows.
// A CSV becomes one sheet named after the file.
func ReadSheets(name string, data []byte) (map[string][][]string, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".xlsx":
		wb, err := OpenWorkbook(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		return wb.sheets, nil
	case ".csv":
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		rows, err := r.ReadAll()
		if err != nil {
			return nil, &Error{Code: "invalid_csv", Message: "this CSV file could not be read: " + err.Error()}
		}
		return map[string][][]string{strings.TrimSuffix(path.Base(name), path.Ext(name)): rows}, nil
	}
	return nil, &Error{Code: "unsupported_file", Message: "only .csv and .xlsx files can be read"}
}

func num(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// Sheets renders the plan back into the template's tabs, so BuildPlan can check it.
func (p Plan) Sheets() map[string][][]string {
	s := map[string][][]string{
		"Categories": {{"Category code", "Category name", "Parent category code", "Description", "Image file name"}},
		"Products": {{"Product code", "Product title", "Description", "Category", "Status", "Tags", "Option 1 name", "Option 1 value",
			"Option 2 name", "Option 2 value", "SKU", "Price", "Compare-at price", "Cost per item", "Weight (grams)", "Barcode"}},
		"Warehouses": {{"Warehouse name", "Address line 1", "Address line 2", "City", "State / region", "Postcode", "Country code", "Contact name", "Contact phone"}},
		"Stock":      {{"SKU", "Warehouse", "Quantity on hand"}},
		"Discounts":  {{"Discount code", "Type", "Value", "Applies to", "Category or product code", "Minimum purchase", "Starts on", "Ends on", "Usage limit"}},
		"Policies":   {{"Policy", "Policy text"}},
		"Storefront": {{"Group", "Setting", "Your value", "Help", "Field name"}},
	}
	for _, c := range p.Categories {
		s["Categories"] = append(s["Categories"], []string{c.Code, c.Name, c.Parent, c.Description, c.Image})
	}
	for _, pr := range p.Products {
		for _, v := range pr.Variants {
			s["Products"] = append(s["Products"], []string{pr.Code, pr.Title, pr.Description, pr.Category, pr.Status, strings.Join(pr.Tags, "; "),
				v.Opt1, v.Val1, v.Opt2, v.Val2, v.SKU, v.Price, v.Compare, v.Cost, num(v.Weight), v.Barcode})
		}
	}
	for _, w := range p.Warehouses {
		s["Warehouses"] = append(s["Warehouses"], []string{w.Name, w.Line1, w.Line2, w.City, w.Region, w.Postcode, w.Country, w.Contact, w.Phone})
	}
	for _, l := range p.Stock {
		s["Stock"] = append(s["Stock"], []string{l.SKU, l.Warehouse, strconv.Itoa(l.Qty)})
	}
	for _, d := range p.Discounts {
		s["Discounts"] = append(s["Discounts"], []string{d.Code, d.Type, d.Value, d.Applies, d.Target, d.MinPurchase, d.Starts, d.Ends, num(d.Limit)})
	}
	if p.Policy != "" {
		s["Policies"] = append(s["Policies"], []string{"Return policy", p.Policy})
	}
	for _, f := range p.Storefront {
		s["Storefront"] = append(s["Storefront"], []string{"", "", f.Value, "", f.Field})
	}
	return s
}

// Validate re-checks a plan that did not come from a workbook (an AI mapping, a
// seller's edits) with exactly the workbook rules: it renders the plan into the
// template's tabs and plans it again. Rows that break a rule are dropped and
// reported; each issue's Ref names the item it is about.
func Validate(p Plan) Plan {
	var pre []Issue
	for _, pr := range p.Products {
		if len(pr.Variants) == 0 {
			pre = append(pre, Issue{Sheet: "Products", Message: pr.Code + " has no SKU and price", Ref: pr.Code})
		}
	}
	sheets := p.Sheets()
	out := BuildPlan(&Workbook{sheets: sheets})
	for i := range out.Issues {
		is := &out.Issues[i]
		rows, refCol := sheets[is.Sheet], map[string]int{"Products": 0, "Categories": 0, "Warehouses": 0, "Discounts": 0, "Stock": 0}[is.Sheet]
		if is.Row >= 2 && is.Row-1 < len(rows) && len(rows[is.Row-1]) > refCol {
			is.Ref = rows[is.Row-1][refCol]
		}
	}
	out.Issues = append(pre, out.Issues...)
	return *out
}
