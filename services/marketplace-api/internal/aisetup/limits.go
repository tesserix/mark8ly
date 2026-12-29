package aisetup

import (
	"fmt"

	"github.com/mark8ly/marketplace-api/internal/assistedonboarding"
	"github.com/mark8ly/onboard"
)

// planTooBig names the first list in a seller-saved plan that is over its cap, with a message.
// Create turns every row into an API call, so an oversized plan would hold the worker for hours.
func planTooBig(p onboard.Plan) (field, msg string) {
	variants := 0
	for _, pr := range p.Products {
		variants += len(pr.Variants)
	}
	for _, c := range []struct {
		field string
		n     int
		max   int
	}{
		{"products", len(p.Products), assistedonboarding.MaxProducts},
		{"variants", variants, 5000},
		{"stock", len(p.Stock), 10000},
		{"categories", len(p.Categories), 500},
		{"warehouses", len(p.Warehouses), 20},
		{"discounts", len(p.Discounts), 100},
		{"storefront", len(p.Storefront), 50},
	} {
		if c.n > c.max {
			return c.field, fmt.Sprintf("one setup imports up to %d %s", c.max, c.field)
		}
	}
	return "", ""
}
