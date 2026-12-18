package shipping

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/shipping/simulator"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"gorm.io/gorm"
)

const managedPrefix = "mark8ly_"

// IsManagedProvider identifies the namespace reserved for platform connections.
func IsManagedProvider(provider string) bool {
	return strings.HasPrefix(strings.ToLower(provider), managedPrefix)
}

// AdapterProvider returns the concrete adapter used by a connection.
func AdapterProvider(provider string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(provider), managedPrefix), "mock_")
}

// ManagedConnection contains deployment-owned metadata, never credential values.
type ManagedConnection struct {
	Simulate           bool     `json:"simulate,omitempty"`
	Scenario           string   `json:"scenario,omitempty"`
	Provider           string   `json:"provider"`
	Countries          []string `json:"countries"`
	Mode               string   `json:"mode"`
	APIKeyParameter    string   `json:"api_key_parameter"`
	SecretKeyParameter string   `json:"secret_key_parameter,omitempty"`
}

// ManagedCatalog supplies immutable platform accounts alongside merchant accounts.
type ManagedCatalog struct{ connections []ManagedConnection }

// NewManagedCatalog validates exact SSM references and country eligibility at boot.
func NewManagedCatalog(raw, prefix string, testOnly bool) (*ManagedCatalog, error) {
	c := &ManagedCatalog{}
	if strings.TrimSpace(raw) == "" {
		return c, nil
	}
	if prefix == "" || !strings.HasPrefix(prefix, "/mark8ly/") || path.Clean(prefix) != prefix || strings.Count(prefix, "/") != 2 {
		return nil, errors.New("shipping: managed SSM prefix must identify one Mark8ly stage")
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c.connections); err != nil {
		return nil, errors.New("shipping: invalid managed connection configuration")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, errors.New("shipping: trailing managed configuration")
	}
	seen := map[string]bool{}
	for i := range c.connections {
		entry := &c.connections[i]
		if seen[entry.Provider] {
			return nil, errors.New("shipping: duplicate managed provider")
		}
		seen[entry.Provider] = true
		if entry.Mode != "test" && entry.Mode != "live" {
			return nil, errors.New("shipping: invalid managed mode")
		}
		validationKey := "configuration-validation"
		if entry.Mode == "test" {
			validationKey = "TEST_configuration-validation"
		}
		provider := entry.Provider
		if provider == "shiprocket" {
			if !entry.Simulate || !testOnly || prefix != "/mark8ly/development" || !slices.Equal(entry.Countries, []string{"IN"}) {
				return nil, errors.New("shipping: Shiprocket requires the India development simulation")
			}
			provider, validationKey = "mark8ly_mock_shiprocket", "TEST_simulation:happy"
		}
		carrier, err := NewCarrier(provider, validationKey, "configuration-validation", entry.Mode, "SG")
		if err != nil || IsManagedProvider(entry.Provider) || len(entry.Countries) == 0 || (testOnly && entry.Mode != "test") {
			return nil, errors.New("shipping: invalid managed provider, countries or mode")
		}
		countries := carrier.SupportedCountries()
		if entry.Simulate && entry.Provider == "shipengine" {
			countries = simulator.ShipEngineCountries()
		}
		for _, country := range entry.Countries {
			if !slices.Contains(countries, country) {
				return nil, errors.New("shipping: managed provider does not support configured country")
			}
		}
		if entry.Simulate {
			if !testOnly || entry.Mode != "test" || entry.APIKeyParameter != "" || entry.SecretKeyParameter != "" {
				return nil, errors.New("shipping: simulations are development-only and cannot use credentials")
			}
			if entry.Provider != "shipengine" && entry.Provider != "delhivery" && entry.Provider != "shiprocket" {
				return nil, errors.New("shipping: no simulator for this provider")
			}
			if entry.Scenario == "" {
				entry.Scenario = "happy"
			}
			if !simulator.ValidScenario(entry.Scenario) {
				return nil, errors.New("shipping: unsupported simulation scenario")
			}
			continue
		}
		if entry.Scenario != "" {
			return nil, errors.New("shipping: scenarios require simulation mode")
		}

		for _, parameter := range []string{entry.APIKeyParameter, entry.SecretKeyParameter} {
			if parameter == "" && parameter == entry.SecretKeyParameter {
				continue
			}
			if !strings.HasPrefix(parameter, prefix+"/shipping/") || path.Clean(parameter) != parameter || strings.ContainsAny(parameter, "*? ") {
				return nil, errors.New("shipping: managed credential must be an exact shipping parameter in this stage")
			}
		}
		if entry.APIKeyParameter == "" {
			return nil, errors.New("shipping: managed API key parameter is required")
		}
	}
	return c, nil
}

// Parameters is the exact allowlist consumed by the read-only secret resolver.
func (c *ManagedCatalog) Parameters() []string {
	var out []string
	if c == nil {
		return out
	}
	for _, entry := range c.connections {
		if entry.APIKeyParameter != "" {
			out = append(out, entry.APIKeyParameter)
		}
		if entry.SecretKeyParameter != "" {
			out = append(out, entry.SecretKeyParameter)
		}
	}
	return out
}

// ForStore builds account metadata scoped to this store and its own warehouse.
func (c *ManagedCatalog) ForStore(storeID, tenantID uuid.UUID, country string, warehouseID *uuid.UUID) []CarrierConfig {
	out := []CarrierConfig{}
	if c == nil {
		return out
	}
	for _, entry := range c.connections {
		if !slices.Contains(entry.Countries, strings.ToUpper(country)) {
			continue
		}
		provider := managedPrefix + entry.Provider
		if entry.Simulate {
			provider = managedPrefix + "mock_" + entry.Provider
		}
		cfg := CarrierConfig{ID: uuid.NewSHA1(storeID, []byte(provider)), StoreID: storeID, TenantID: tenantID, Provider: provider,
			APIKey: "ssm://" + entry.APIKeyParameter, Mode: entry.Mode, Enabled: true, WarehouseID: warehouseID, DefaultParcelWeightGrams: 500,
			AutoSchedulePickup: false, DefaultPickupSlotStart: "14:00:00", DefaultPickupSlotEnd: "18:00:00"}
		if entry.Simulate {
			cfg.APIKey = "simulation://" + entry.Provider + "/" + entry.Scenario
		}
		if entry.SecretKeyParameter != "" {
			cfg.SecretKey = "ssm://" + entry.SecretKeyParameter
		}
		out = append(out, cfg)
	}
	return out
}

// Configs resolves an existing store and its default warehouse without writing rows.
func (c *ManagedCatalog) Configs(ctx context.Context, db *gorm.DB, storeID string) ([]CarrierConfig, error) {
	if c == nil || len(c.connections) == 0 {
		return []CarrierConfig{}, nil
	}
	var store struct {
		ID, TenantID uuid.UUID
		CountryCode  string
	}
	if err := db.WithContext(ctx).Table("stores").Select("id, tenant_id, country_code").Where("id = ?", storeID).Take(&store).Error; err != nil {
		return nil, fmt.Errorf("shipping: load managed store: %w", err)
	}
	wh, err := warehouse.NewRepository().DefaultForStore(ctx, db, storeID)
	var warehouseID *uuid.UUID
	if err == nil {
		id, parseErr := uuid.Parse(wh.ID)
		if parseErr != nil {
			return nil, parseErr
		}
		warehouseID = &id
	} else if !errors.Is(err, warehouse.ErrNotFound) {
		return nil, err
	}
	return c.ForStore(store.ID, store.TenantID, store.CountryCode, warehouseID), nil
}

type managedRepository struct {
	Repository
	db      *gorm.DB
	catalog *ManagedCatalog
}

// WithManagedAccounts adds read-only platform connections to the existing repository.
func WithManagedAccounts(repo Repository, db *gorm.DB, catalog *ManagedCatalog) Repository {
	return &managedRepository{Repository: repo, db: db, catalog: catalog}
}

func (r *managedRepository) GetCarrierConfig(ctx context.Context, storeID, provider string) (*CarrierConfig, error) {
	if !IsManagedProvider(provider) {
		return r.Repository.GetCarrierConfig(ctx, storeID, provider)
	}
	cfgs, err := r.catalog.Configs(ctx, r.db, storeID)
	if err != nil {
		return nil, err
	}
	for _, cfg := range cfgs {
		if cfg.Provider == provider {
			return &cfg, nil
		}
	}
	return nil, errors.New("shipping: managed carrier unavailable for this store")
}

func (r *managedRepository) ListCarrierConfigs(ctx context.Context, storeID string) ([]CarrierConfig, error) {
	own, err := r.Repository.ListCarrierConfigs(ctx, storeID)
	if err != nil {
		return nil, err
	}
	managed, err := r.catalog.Configs(ctx, r.db, storeID)
	if err != nil {
		return nil, err
	}
	return append(managed, own...), nil
}

func (r *managedRepository) UpsertCarrierConfig(ctx context.Context, cfg *CarrierConfig) error {
	if IsManagedProvider(cfg.Provider) {
		return errors.New("shipping: managed connections are read-only")
	}
	return r.Repository.UpsertCarrierConfig(ctx, cfg)
}

// GetShipmentByTrackingNumber includes platform accounts, rejecting ambiguous AWBs.
func (r *managedRepository) GetShipmentByTrackingNumber(ctx context.Context, carrier, trackingNumber string) (*ShipmentRecord, error) {
	var records []ShipmentRecord
	err := r.db.WithContext(ctx).Where("carrier IN ? AND tracking_number = ?", []string{carrier, managedPrefix + carrier}, trackingNumber).Limit(2).Find(&records).Error
	if err != nil {
		return nil, errors.New("shipping: tracking lookup failed")
	}
	if len(records) != 1 {
		return nil, errors.New("shipping: tracking number unavailable or ambiguous")
	}
	return &records[0], nil
}

// ManagedWarehouseName avoids pickup-location collisions across platform tenants.
func ManagedWarehouseName(provider, warehouseID, name string) string {
	if IsManagedProvider(provider) && AdapterProvider(provider) == "delhivery" {
		return "m8-" + warehouseID
	}
	return name
}

// Supports indicates deployment configuration exists for this store country.
func (c *ManagedCatalog) Supports(country string) bool {
	if c == nil {
		return false
	}
	for _, entry := range c.connections {
		if slices.Contains(entry.Countries, strings.ToUpper(country)) {
			return true
		}
	}
	return false
}

func (c *ManagedCatalog) SimulationReferences() map[string]string {
	refs := map[string]string{}
	if c == nil {
		return refs
	}
	for _, entry := range c.connections {
		if entry.Simulate {
			refs["simulation://"+entry.Provider+"/"+entry.Scenario] = "TEST_simulation:" + entry.Scenario
		}
	}
	return refs
}

// ShiprocketPilotEnabled relies on the development-only IN validation at startup.
func (c *ManagedCatalog) ShiprocketPilotEnabled() bool {
	return c != nil && slices.ContainsFunc(c.connections, func(m ManagedConnection) bool { return m.Provider == "shiprocket" && m.Simulate && m.Mode == "test" })
}
