package shipping

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/shopspring/decimal"
)

type StationOrder struct {
	DeliveryUpdate string   `json:"delivery_update,omitempty"`
	ID             string   `json:"shipment_id"`
	Reference      string   `json:"external_shipment_id"`
	Number         string   `json:"shipment_number"`
	Status         string   `json:"shipment_status"`
	Errors         []string `json:"errors,omitempty"`
}

type PaidOrder struct {
	ShipmentRequest
	Number       string
	AmountPaid   decimal.Decimal
	ShippingPaid decimal.Decimal
	TaxPaid      decimal.Decimal
	UnitPrices   []decimal.Decimal
}

// ExportOrder creates an awaiting-shipment order. No rate or label purchase
// is requested. The caller serializes exports per order across processes.
func (c *ShipStationV2Carrier) ExportOrder(ctx context.Context, in PaidOrder) (StationOrder, error) {
	var empty StationOrder
	if in.OrderID == "" || in.Number == "" || len(in.Items) == 0 || len(in.UnitPrices) != len(in.Items) || !in.AmountPaid.IsPositive() {
		return empty, errors.New("invalid order")
	}
	request := func(method, path string, body any) ([]StationOrder, error) {
		resp, err := c.doJSON(ctx, method, path, body)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var out struct {
			Shipments []StationOrder `json:"shipments"`
			HasErrors bool           `json:"has_errors"`
			Total     int            `json:"total"`
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out) != nil || out.HasErrors || out.Shipments == nil || out.Total > len(out.Shipments) || len(out.Shipments) > 1 {
			return nil, fmt.Errorf("shipstation: order result unconfirmed (HTTP %d)", resp.StatusCode)
		}
		if len(out.Shipments) == 1 {
			s := out.Shipments[0]
			if s.Reference != in.OrderID || s.Number != in.Number || s.ID == "" || s.Status == "" || len(s.Errors) > 0 {
				return nil, errors.New("shipstation: order mismatch")
			}
		}
		return out.Shipments, nil
	}
	rows, err := request(http.MethodGet, "/v2/shipments?external_shipment_id="+url.QueryEscape(in.OrderID), nil)
	if err != nil {
		return empty, err
	}
	if len(rows) == 1 {
		return rows[0], nil
	}
	items := make([]map[string]any, 0, len(in.Items))
	weight := 0
	for i, p := range in.Items {
		weight += p.Quantity * p.WeightGrams
		items = append(items, map[string]any{"name": p.Title, "sku": p.SKU, "quantity": p.Quantity, "unit_price": in.UnitPrices[i].InexactFloat64()})
	}
	money := func(value decimal.Decimal) map[string]any {
		return map[string]any{"currency": strings.ToLower(in.CurrencyCode), "amount": value.InexactFloat64()}
	}
	shipment := map[string]any{
		"shipment_number": in.Number, "external_shipment_id": in.OrderID, "create_sales_order": true,
		"ship_from": toSEAddress(in.FromAddress), "ship_to": toSEAddress(in.ToAddress),
		"packages": []sePackage{{Weight: seWeight{Value: float64(weight) / 1000, Unit: "kilogram"}, Dimensions: resolvePackageDimensions(in.Items)}},
		"items":    items, "amount_paid": money(in.AmountPaid),
		"shipping_paid": money(in.ShippingPaid),
		"tax_paid":      money(in.TaxPaid),
	}
	rows, err = request(http.MethodPost, "/v2/shipments", map[string]any{"shipments": []any{shipment}})
	if err != nil {
		return empty, err
	}
	if len(rows) != 1 {
		return empty, errors.New("shipstation: order creation unconfirmed")
	}
	return rows[0], nil
}
