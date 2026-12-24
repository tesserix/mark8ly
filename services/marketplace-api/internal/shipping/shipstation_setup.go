package shipping

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var ErrStationPlan = errors.New("shipstation: endpoint requires a different billing plan or additional features")

var ErrShipStationWarehouseConflict = errors.New("a ShipStation warehouse already uses this name with a different address")

type SetupOptions struct {
	PublishWarehouse bool
	RequireCarrier   bool
}

type ShipStationSetup struct {
	Carriers  int    `json:"carriers"`
	Warehouse string `json:"warehouse"`
}

type stationWarehouse struct {
	ID     string    `json:"warehouse_id,omitempty"`
	Name   string    `json:"name"`
	Origin seAddress `json:"origin_address"`
	Return seAddress `json:"return_address"`
}

func sameOrigin(a, b seAddress) bool {
	// State compared as a code, so "NSW" and "New South Wales" are the same place.
	for _, pair := range [][2]string{{a.AddressLine1, b.AddressLine1}, {a.AddressLine2, b.AddressLine2}, {a.CityLocality, b.CityLocality}, {auState(a.StateProvince), auState(b.StateProvince)}, {a.PostalCode, b.PostalCode}, {a.CountryCode, b.CountryCode}} {
		if !strings.EqualFold(strings.TrimSpace(pair[0]), strings.TrimSpace(pair[1])) {
			return false
		}
	}
	return true
}

// Setup checks the account before sending any address. Only explicit publication
// creates a location. Existing ShipStation warehouses are never overwritten.
func (c *ShipStationV2Carrier) Setup(ctx context.Context, name string, origin Address, opts SetupOptions) (ShipStationSetup, error) {
	var result ShipStationSetup
	ids, err := c.fetchCarrierIDs(ctx)
	if err != nil {
		return result, err
	}
	result.Carriers = len(ids)
	address := toSEAddress(origin)
	result.Warehouse = "missing"
	list, err := c.doJSON(ctx, http.MethodGet, "/v2/warehouses", nil)
	if err != nil {
		return result, err
	}
	defer list.Body.Close()
	var data struct {
		Warehouses []stationWarehouse `json:"warehouses"`
	}
	if list.StatusCode != http.StatusOK || json.NewDecoder(list.Body).Decode(&data) != nil || data.Warehouses == nil {
		return result, errors.New("shipstation: warehouse list unavailable")
	}
	for _, wh := range data.Warehouses {
		if sameOrigin(address, wh.Origin) {
			result.Warehouse = "matched"
			return result, nil
		}
		if strings.EqualFold(strings.TrimSpace(wh.Name), strings.TrimSpace(name)) {
			result.Warehouse = "conflict"
		}
	}
	if !opts.PublishWarehouse || (opts.RequireCarrier && result.Carriers == 0) {
		return result, nil
	}
	if result.Warehouse == "conflict" {
		return result, ErrShipStationWarehouseConflict
	}
	if name == "" || origin.Line1 == "" || origin.City == "" || origin.PostalCode == "" || origin.Phone == "" || origin.CountryCode == "" {
		return result, errors.New("shipstation: incomplete warehouse")
	}
	resp, err := c.doJSON(ctx, http.MethodPost, "/v2/warehouses", stationWarehouse{Name: name, Origin: address, Return: address})
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	var created stationWarehouse
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&created) != nil || created.ID == "" {
		return result, fmt.Errorf("shipstation: warehouse creation unconfirmed (HTTP %d)", resp.StatusCode)
	}
	result.Warehouse = "created"
	return result, nil
}
