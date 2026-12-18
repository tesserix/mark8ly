package shipping

import (
	"context"
	"fmt"
	"github.com/mark8ly/marketplace-api/internal/shipping/simulator"
	"io"
	"net/http"
	"strings"
)

func IsSimulatedProvider(provider string) bool { return strings.HasPrefix(provider, "mark8ly_mock_") }

func newSimulatedCarrier(provider, key, mode string) (Carrier, error) {
	if mode != "test" || !strings.HasPrefix(key, "TEST_simulation:") {
		return nil, fmt.Errorf("shipping: invalid simulation configuration")
	}
	adapter := AdapterProvider(provider)
	transport, err := simulator.New(adapter, strings.TrimPrefix(key, "TEST_simulation:"))
	if err != nil {
		return nil, err
	}
	client := &http.Client{Transport: transport}
	switch adapter {
	case "shiprocket":
		return newShiprocketCarrier("simulation@example.invalid", key, client, true), nil
	case "shipengine":
		carrier := newShipStationV2Carrier(key)
		carrier.baseURL = "https://simulation.shipengine.invalid"
		carrier.client = client
		return &simulatedShipEngine{carrier}, nil
	case "delhivery":
		carrier := NewDelhiveryCarrier(key, "test")
		carrier.baseURL = "https://simulation.delhivery.invalid"
		carrier.client = client
		carrier.managed = true
		return carrier, nil
	}
	return nil, fmt.Errorf("shipping: no simulation adapter for provider")
}

type simulatedShipEngine struct{ *ShipStationV2Carrier }

func (c *simulatedShipEngine) SupportedCountries() []string { return simulator.ShipEngineCountries() }

func (c *simulatedShipEngine) CreateShipment(ctx context.Context, in ShipmentRequest) (*Shipment, error) {
	shipment, err := c.ShipStationV2Carrier.CreateShipment(ctx, in)
	if err == nil {
		shipment.LabelURL = ""
	} // Download through the authenticated label route.
	return shipment, err
}

func (c *simulatedShipEngine) FetchLabel(ctx context.Context, tracking string) ([]byte, string, error) {
	if _, err := c.labelIDForTracking(ctx, tracking); err != nil {
		return nil, "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v2/downloads/"+tracking+".pdf", nil)
	if err != nil {
		return nil, "", err
	}
	response, err := c.client.Do(request)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("simulation: label unavailable")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return data, response.Header.Get("Content-Type"), err
}
