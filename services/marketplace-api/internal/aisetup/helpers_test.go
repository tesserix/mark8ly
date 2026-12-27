package aisetup

import "github.com/mark8ly/onboard"

func prod(code, title string, skus ...string) onboard.Product {
	p := onboard.Product{Code: code, Title: title, Status: "active"}
	for _, s := range skus {
		p.Variants = append(p.Variants, onboard.Variant{SKU: s, Price: "1"})
	}
	return p
}

func planWith(ps ...onboard.Product) onboard.Plan { return onboard.Plan{Products: ps} }
