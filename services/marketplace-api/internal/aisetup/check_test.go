package aisetup

import (
	"testing"

	"github.com/mark8ly/onboard"
)

func TestCheckKeepsRowsToFix(t *testing.T) {
	p := onboard.Plan{
		Categories: []onboard.Category{{Code: "hats", Name: "Hats"}, {Code: "gift", Name: "Gift"}, {Code: "wear", Name: "Wear"}, {Code: "tops", Name: "Tops", Parent: "wear"}},
		Products: []onboard.Product{
			{Code: "beanie", Title: "Beanie", Category: "hats", Status: "active", Variants: []onboard.Variant{{SKU: "B-1", Price: ""}}},
			{Code: "tee", Title: "Tee", Category: "tops", Status: "active", Variants: []onboard.Variant{{SKU: "T-1", Price: "10"}}},
		},
	}
	got := check(p)
	if len(got.Products) != 2 {
		t.Fatalf("a row with a problem must stay so the seller can fix it: %+v", got.Products)
	}
	found := false
	for _, i := range got.Issues {
		found = found || i.Ref == "beanie"
	}
	if !found {
		t.Errorf("want an issue pointing at beanie, got %+v", got.Issues)
	}
	names := []string{}
	for _, c := range got.Categories {
		names = append(names, c.Code)
	}
	if len(names) != 3 || names[0] != "hats" || names[1] != "wear" || names[2] != "tops" {
		t.Errorf("unused categories go, parents of used ones stay: %v", names)
	}
}
