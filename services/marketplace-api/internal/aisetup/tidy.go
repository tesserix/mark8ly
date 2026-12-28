package aisetup

import (
	"strings"

	"github.com/mark8ly/onboard"
)

// useStoreWarehouses points stock at the store's own warehouses. A warehouse with the same name
// as one the store has takes the store's address; one the files give no address for (the
// "Main warehouse" fallback) is replaced by the store's first warehouse. have is the store's
// warehouses, default first. Returns notes for the seller.
func useStoreWarehouses(p *onboard.Plan, have []onboard.Warehouse) []string {
	if len(have) == 0 {
		return nil
	}
	byName := map[string]onboard.Warehouse{}
	for _, w := range have {
		byName[strings.ToLower(w.Name)] = w
	}
	var notes []string
	moved := map[string]string{} // lower-case plan name → store warehouse name
	kept := p.Warehouses[:0:0]
	added := map[string]bool{}
	for _, w := range p.Warehouses {
		to, ok := byName[strings.ToLower(w.Name)]
		switch {
		case ok:
		case w.Line1 == "":
			to = have[0]
			notes = append(notes, "Your files gave no address for "+w.Name+", so its stock goes to your warehouse "+to.Name+".")
		default:
			kept = append(kept, w)
			continue
		}
		moved[strings.ToLower(w.Name)] = to.Name
		if !added[to.Name] {
			added[to.Name] = true
			kept = append(kept, to)
		}
	}
	p.Warehouses = kept
	for i, s := range p.Stock {
		if to, ok := moved[strings.ToLower(s.Warehouse)]; ok {
			p.Stock[i].Warehouse = to
		}
	}
	return notes
}

// categoryCodes turns a category name the AI used where a code belongs ("Scarves") into its code.
func categoryCodes(p *onboard.Plan) {
	code := map[string]string{}
	for _, c := range p.Categories {
		code[strings.ToLower(c.Name)] = c.Code
		code[strings.ToLower(c.Code)] = c.Code
	}
	for i, pr := range p.Products {
		if c, ok := code[strings.ToLower(pr.Category)]; ok {
			p.Products[i].Category = c
		}
	}
	for i, d := range p.Discounts {
		if c, ok := code[strings.ToLower(d.Target)]; ok && d.Applies == "category" {
			p.Discounts[i].Target = c
		}
	}
}
