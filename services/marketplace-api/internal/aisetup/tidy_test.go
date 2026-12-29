package aisetup

import (
	"reflect"
	"testing"

	"github.com/mark8ly/onboard"
)

func TestUseStoreWarehousesMovesStockFromAnInventedWarehouse(t *testing.T) {
	shop := onboard.Warehouse{Name: "Gent shop", Line1: "Veldstraat 1", City: "Gent", Postcode: "9000", Country: "BE", Phone: "+32 9 000 00 00"}
	p := onboard.Plan{
		Warehouses: []onboard.Warehouse{{Name: "Main warehouse", Country: "BE"}},
		Stock:      []onboard.StockLine{{SKU: "A", Warehouse: "Main warehouse", Qty: 3}, {SKU: "B", Warehouse: "main warehouse", Qty: 1}},
	}
	notes := useStoreWarehouses(&p, []onboard.Warehouse{shop})
	if !reflect.DeepEqual(p.Warehouses, []onboard.Warehouse{shop}) {
		t.Fatalf("warehouses = %+v", p.Warehouses)
	}
	for _, s := range p.Stock {
		if s.Warehouse != "Gent shop" {
			t.Fatalf("stock still at %q", s.Warehouse)
		}
	}
	if len(notes) != 1 {
		t.Fatalf("notes = %v", notes)
	}
}

func TestUseStoreWarehousesUsesTheStoreCopyOfASameNamedWarehouse(t *testing.T) {
	main := onboard.Warehouse{Name: "Main warehouse", Line1: "Veldstraat 1", City: "Gent", Postcode: "9000", Country: "BE", Phone: "+32 9 000 00 00"}
	p := onboard.Plan{
		Warehouses: []onboard.Warehouse{{Name: "main warehouse"}},
		Stock:      []onboard.StockLine{{SKU: "A", Warehouse: "main warehouse", Qty: 3}},
	}
	useStoreWarehouses(&p, []onboard.Warehouse{{Name: "Other", Line1: "x"}, main})
	if !reflect.DeepEqual(p.Warehouses, []onboard.Warehouse{main}) || p.Stock[0].Warehouse != "Main warehouse" {
		t.Fatalf("plan = %+v", p)
	}
}

func TestUseStoreWarehousesKeepsARealAddressFromTheFiles(t *testing.T) {
	depot := onboard.Warehouse{Name: "Depot", Line1: "Kaai 2", City: "Antwerpen", Postcode: "2000", Country: "BE", Phone: "1"}
	p := onboard.Plan{Warehouses: []onboard.Warehouse{depot}, Stock: []onboard.StockLine{{SKU: "A", Warehouse: "Depot"}}}
	useStoreWarehouses(&p, []onboard.Warehouse{{Name: "Gent shop", Line1: "Veldstraat 1"}})
	if !reflect.DeepEqual(p.Warehouses, []onboard.Warehouse{depot}) || p.Stock[0].Warehouse != "Depot" {
		t.Fatalf("plan = %+v", p)
	}
}

func TestUseStoreWarehousesLeavesAnAddresslessOneWhenTheStoreHasNone(t *testing.T) {
	p := onboard.Plan{Warehouses: []onboard.Warehouse{{Name: "Main warehouse"}}, Stock: []onboard.StockLine{{SKU: "A", Warehouse: "Main warehouse"}}}
	if notes := useStoreWarehouses(&p, nil); len(notes) != 0 || len(p.Warehouses) != 1 {
		t.Fatalf("plan = %+v, notes %v", p, notes)
	}
}

func TestCategoryCodesFromNames(t *testing.T) {
	p := onboard.Plan{
		Categories: []onboard.Category{{Code: "scarves", Name: "Scarves"}, {Code: "t-shirts", Name: "T-shirts"}},
		Products:   []onboard.Product{{Code: "a", Category: "Scarves"}, {Code: "b", Category: "t-shirts"}, {Code: "c", Category: "SCARVES"}, {Code: "d", Category: "Hats"}},
		Discounts:  []onboard.Discount{{Code: "X", Applies: "category", Target: "T-shirts"}},
	}
	categoryCodes(&p)
	got := []string{p.Products[0].Category, p.Products[1].Category, p.Products[2].Category, p.Products[3].Category, p.Discounts[0].Target}
	if want := []string{"scarves", "t-shirts", "scarves", "Hats", "t-shirts"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
