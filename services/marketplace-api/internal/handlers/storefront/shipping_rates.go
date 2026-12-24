// Package storefront — shipping_rates.go: POST /storefront/stores/:storeSlug/shipping-rates.
// Calculates available shipping rates for a cart by resolving the store's
// carrier config, instantiating the carrier, and applying handling fees
// and free-shipping thresholds.
package storefront

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/checkoutcore"
	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/delivery"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
)

// ShippingRatesHandler serves shipping rate quotes for a store.
type ShippingRatesHandler struct {
	managed     *shipping.ManagedCatalog
	db          *gorm.DB
	encryptor   crypto.Encryptor
	secretStore carriersecrets.Store
	logger      *slog.Logger
	// warehouseRepo resolves a carrier config's warehouse_id (#177, the
	// read half) to the store-level warehouses row. Stateless, so
	// constructing it here costs nothing.
	warehouseRepo *warehouse.Repository
	// carrierFactory, when set, substitutes a stub Carrier without
	// standing up a live provider or an HTTPS test server — mirrors
	// (*ShipmentsHandler).WithCarrierFactory in internal/handlers/admin.
	// Production code never sets this.
	carrierFactory func(provider string) (shipping.Carrier, bool)
	// delivery prices own delivery options; nil means a store in own mode
	// has no options to offer.
	delivery *delivery.Service
}

// NewShippingRatesHandler constructs a ShippingRatesHandler.
func NewShippingRatesHandler(db *gorm.DB, enc crypto.Encryptor, logger *slog.Logger) *ShippingRatesHandler {
	return &ShippingRatesHandler{db: db, encryptor: enc, logger: logger, warehouseRepo: warehouse.NewRepository()}
}

// WithSecretStore wires a carriersecrets.Store so the storefront
// rate endpoint can resolve gsm:// references and rewrite legacy
// rows on read. Chainable.
func (h *ShippingRatesHandler) WithSecretStore(s carriersecrets.Store) *ShippingRatesHandler {
	h.secretStore = s
	return h
}

// WithDelivery wires the own-delivery options service. Chainable.
func (h *ShippingRatesHandler) WithDelivery(svc *delivery.Service) *ShippingRatesHandler {
	h.delivery = svc
	return h
}

// WithCarrierFactory lets tests substitute a stub Carrier without
// requiring a live provider or an HTTPS test server. Returns the receiver
// for chaining. Production code never sets this.
func (h *ShippingRatesHandler) WithCarrierFactory(fn func(provider string) (shipping.Carrier, bool)) *ShippingRatesHandler {
	h.carrierFactory = fn
	return h
}

// resolveCredential routes one stored reference/ciphertext to
// plaintext via the Store when wired, or the Encryptor otherwise.
func (h *ShippingRatesHandler) resolveCredential(ctx context.Context, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	if h.secretStore != nil {
		return h.secretStore.Get(ctx, ref)
	}
	return h.encryptor.Decrypt(ref)
}

// shippingRateItemRequest is a single item in the rate request body.
type shippingRateItemRequest struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"variant_id"`
	Quantity    int     `json:"quantity"     binding:"required,min=1"`
	WeightGrams int     `json:"weight_grams" binding:"required,min=1"`
	LengthCM    float64 `json:"length_cm,omitempty"`
	WidthCM     float64 `json:"width_cm,omitempty"`
	HeightCM    float64 `json:"height_cm,omitempty"`
}

// shippingRateAddressRequest is the destination address.
type shippingRateAddressRequest struct {
	Line1       string `json:"line1"        binding:"required"`
	City        string `json:"city"         binding:"required"`
	Region      string `json:"region"`
	PostalCode  string `json:"postal_code"`
	CountryCode string `json:"country_code" binding:"required,len=2"`
}

// shippingRatesRequest is the wire body for POST .../shipping-rates.
type shippingRatesRequest struct {
	Items  []shippingRateItemRequest  `json:"items"   binding:"required,min=1,dive"`
	ShipTo shippingRateAddressRequest `json:"ship_to" binding:"required"`
}

// reachesFreeShipping is the free-shipping rule shared by the rates endpoint
// and checkout: a configured, non-zero minimum that the subtotal meets.
func reachesFreeShipping(min *decimal.Decimal, subtotal decimal.Decimal) bool {
	return min != nil && !min.IsZero() && subtotal.GreaterThanOrEqual(*min)
}

// cartReachesFreeShipping applies reachesFreeShipping to the rate request's
// lines priced from the catalog, as checkout prices them (store-scoped),
// never a client total. A line with no or an unknown variant adds 0: the
// rates endpoint accepts such lines (see rateItemsToOriginLines) and
// checkout rejects them, so understating only hides a free label.
// Personalisation surcharges are not in rate requests, so right at the
// threshold the label can say paid where checkout charges free; the charge
// is authoritative.
func (h *ShippingRatesHandler) cartReachesFreeShipping(ctx context.Context, storeID string, items []shippingRateItemRequest, min *decimal.Decimal) bool {
	if min == nil || min.IsZero() {
		return false
	}
	pricer := checkoutcore.NewDBCatalogPricer(h.db)
	subtotal := decimal.Zero
	for _, it := range items {
		if it.VariantID == "" {
			continue
		}
		price, err := pricer.PriceFor(ctx, storeID, it.VariantID)
		if err != nil {
			if !errors.Is(err, checkoutcore.ErrCatalogItemNotFound) && h.logger != nil {
				h.logger.Warn("shipping_rates: pricing line for free shipping failed", "store_id", storeID, "err", err)
			}
			continue
		}
		subtotal = subtotal.Add(price.Amount.Mul(decimal.NewFromInt(int64(it.Quantity))))
	}
	return reachesFreeShipping(min, subtotal)
}

// shippingRateResponse is a single rate option in the response.
type shippingRateResponse struct {
	Provider      string `json:"provider,omitempty"`
	International bool   `json:"international,omitempty"`
	Simulation    bool   `json:"simulation,omitempty"`
	ServiceName   string `json:"service_name,omitempty"`
	// Tier is "standard", "express" or "overnight" when carrier quotes are
	// grouped by speed; Name then holds the shopper-facing label.
	Tier          string `json:"tier,omitempty"`
	Service       string `json:"service"`
	Carrier       string `json:"carrier"`
	Price         string `json:"price"`
	CurrencyCode  string `json:"currency_code"`
	EstimatedDays int    `json:"estimated_days"`
	// ShipmentCount is additive (#541): the number of parcels/origins
	// this quote combines. Omitted (zero value) on the single-origin
	// path, which is unchanged from before #541 — existing storefront
	// clients that ignore this field keep working.
	ShipmentCount int `json:"shipment_count,omitempty"`
	// Name and Estimate are set on own delivery options only.
	Name     string `json:"name,omitempty"`
	Estimate string `json:"estimate,omitempty"`
}

// stores.shipping_mode value for own delivery, the carrier name its rates and
// orders carry, and the shipping_service prefix of an option id.
const (
	ownMode          = "own"
	ownCarrier       = "own"
	ownServicePrefix = "own:"
)

// cutOwnService splits "own:<option id>" (prefix case-insensitive).
func cutOwnService(service string) (string, bool) {
	s := strings.TrimSpace(service)
	if len(s) < len(ownServicePrefix) || !strings.EqualFold(s[:len(ownServicePrefix)], ownServicePrefix) {
		return "", false
	}
	return s[len(ownServicePrefix):], true
}

// deliverySettings reads the delivery mode, free-shipping minimum and options
// fresh: the store in the request context comes from the slug cache and can
// be minutes stale after a mode switch. Unwired: cached mode, no options.
func deliverySettings(ctx context.Context, svc *delivery.Service, store *stores.Store) (delivery.Settings, error) {
	if svc == nil {
		return delivery.Settings{Mode: store.ShippingMode}, nil
	}
	return svc.Get(ctx, store.ID)
}

// carrierConfigRow mirrors the shipping_carrier_configs table for direct
// DB reads. The shipping.CarrierConfig GORM model uses uuid.UUID fields
// which don't match a string store_id lookup, so we use a local projection.
//
// ID + TenantID are loaded so MaybeRewrap can scope the lazy migration
// and we know which row to UPDATE when we rewrite a legacy inline
// reference to a gsm:// reference.
type carrierConfigRow struct {
	ID              string           `gorm:"column:id"`
	TenantID        string           `gorm:"column:tenant_id"`
	Provider        string           `gorm:"column:provider"`
	APIKey          string           `gorm:"column:api_key_encrypted"`
	SecretKey       string           `gorm:"column:secret_key_encrypted"`
	Mode            string           `gorm:"column:mode"`
	HandlingFee     decimal.Decimal  `gorm:"column:handling_fee"`
	FreeShippingMin *decimal.Decimal `gorm:"column:free_shipping_min"`
	IsActive        bool             `gorm:"column:is_active"`
	// WarehouseID points at the store-level warehouses row (migration
	// 000095, #177). Nullable — see resolveWarehouseAddress for what
	// happens when it's nil or dangling. #484 dropped the legacy
	// warehouse_* column fields from this projection; they are no
	// longer read anywhere.
	WarehouseID *string `gorm:"column:warehouse_id"`
	// DefaultParcelWeightGrams (migration 000120) is the weight to assume
	// for a variant that carries none. See parcelWeightGrams.
	DefaultParcelWeightGrams int `gorm:"column:default_parcel_weight_grams"`
}

// FallbackParcelWeightGrams is the weight assumed for a variant with no
// weight of its own when the store has not configured one. 500 matches
// what storefront checkout has always sent for that case, so nothing a
// shopper is quoted changes.
const FallbackParcelWeightGrams = 500

// parcelWeightGrams resolves the weight to send a carrier for one line.
//
// A zero weight is not a rounding detail: ShipEngine answers "Packages
// must weigh more than zero kg" and returns NO rates, so an order that
// quoted fine at checkout fails outright on submit. That is exactly what
// happened on the-bondi-store — the storefront applied a 500g fallback
// when fetching the quote, the server applied none when placing the
// order, and every product without a weight could be priced but never
// bought.
//
// Both paths now resolve the fallback here so they cannot drift apart.
func parcelWeightGrams(variantWeight *int, configured int) int {
	if variantWeight != nil && *variantWeight > 0 {
		return *variantWeight
	}
	if configured > 0 {
		return configured
	}
	return FallbackParcelWeightGrams
}

func (carrierConfigRow) TableName() string { return "shipping_carrier_configs" }

// rateItemsToOriginLines adapts the wire request items to originLineItem
// for buildOriginGroups. Returns errMissingVariantID for any item with no
// variant_id — shippingRateItemRequest.VariantID deliberately has no
// binding:"required" tag, so this is a real, expected input shape, not a
// validation bug.
func rateItemsToOriginLines(items []shippingRateItemRequest) ([]originLineItem, error) {
	lines := make([]originLineItem, 0, len(items))
	for _, it := range items {
		if it.VariantID == "" {
			return nil, errMissingVariantID
		}
		lines = append(lines, originLineItem{
			VariantID: it.VariantID,
			Quantity:  it.Quantity,
			Parcel: shipping.ParcelItem{
				WeightGrams: it.WeightGrams,
				LengthCM:    it.LengthCM,
				WidthCM:     it.WidthCM,
				HeightCM:    it.HeightCM,
			},
		})
	}
	return lines, nil
}

// GetRates handles POST /storefront/stores/:storeSlug/shipping-rates.
func (h *ShippingRatesHandler) GetRates(c *gin.Context) {
	storeVal, ok := c.Get("store")
	if !ok {
		respondNotFound(c)
		return
	}
	store, ok := storeVal.(*stores.Store)
	if !ok || store == nil {
		respondNotFound(c)
		return
	}

	var req shippingRatesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error":   "validation_failed",
			"message": err.Error(),
		})
		return
	}

	ctx := c.Request.Context()

	ownRates := []shippingRateResponse{}
	// Manual options coexist with configured platform shipping.
	settings, err := deliverySettings(ctx, h.delivery, store)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipping_rates: delivery settings lookup failed", "store_id", store.ID, "err", err)
		}
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "internal server error"})
		return
	}
	if len(settings.Options) > 0 && strings.EqualFold(req.ShipTo.CountryCode, store.CountryCode) {
		free := h.cartReachesFreeShipping(ctx, store.ID, req.Items, settings.FreeShippingMin)

		for _, o := range settings.Options {
			if !o.Enabled {
				continue
			}
			price := o.Price
			if free {
				price = decimal.Zero
			}
			row := shippingRateResponse{Service: ownServicePrefix + o.ID, Carrier: ownCarrier, Name: o.Name,
				Price: price.StringFixed(2), CurrencyCode: store.CurrencyCode}
			if o.Estimate != nil {
				row.Estimate = *o.Estimate
			}
			ownRates = append(ownRates, row)
		}
	}
	if settings.ManualDelivery {
		c.JSON(http.StatusOK, gin.H{"data": ownRates})
		return
	}

	// Look up country to get the list of shipping carriers for the store's country.
	var sc country.SupportedCountry
	if err := h.db.WithContext(ctx).
		Where("country_code = ? AND is_active = true", store.CountryCode).
		First(&sc).Error; err != nil {
		if h.logger != nil {
			h.logger.Error("shipping_rates: country lookup failed",
				"country_code", store.CountryCode,
				"err", err)
		}
		c.JSON(http.StatusOK, gin.H{"data": ownRates})
		return
	}

	configs, err := loadCarrierConnections(ctx, h.db, h.managed, store.ID)
	if err != nil {
		if len(ownRates) > 0 {
			c.JSON(http.StatusOK, gin.H{"data": ownRates})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "Unable to load shipping connections."})
		return
	}
	var carrierRates []shippingRateResponse
	successes, attempts := 0, 0
	for _, cfg := range configs {
		if !strings.EqualFold(req.ShipTo.CountryCode, store.CountryCode) && cfg.Provider != "easyship" {
			continue
		}
		if !eligibleShippingConnection(cfg.Provider, sc.ShippingCarriers) {
			continue
		}
		attempts++
		rates, quoteErr := h.quoteConnection(ctx, store, req, cfg)
		if quoteErr != nil {
			if h.logger != nil {
				h.logger.Warn("shipping connection quote unavailable", "provider", cfg.Provider)
			}
			continue
		}
		successes++
		for i := range rates {
			rates[i].International = !strings.EqualFold(req.ShipTo.CountryCode, store.CountryCode)
		}
		carrierRates = append(carrierRates, rates...)
	}
	result := append(ownRates, groupBySpeed(carrierRates)...)
	if attempts > 0 && successes == 0 && len(result) == 0 {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "shipping_unavailable", "message": "Shipping rates are temporarily unavailable."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}

func (h *ShippingRatesHandler) quoteConnection(ctx context.Context, store *stores.Store, req shippingRatesRequest, cfg carrierConfigRow) ([]shippingRateResponse, error) {
	if cfg.Provider == "shippit" {
		if cfg.WarehouseID == nil || h.secretStore == nil {
			return nil, fmt.Errorf("Shippit credential configuration unavailable")
		}
		if err := carriersecrets.ValidateTenantShippingReference(cfg.APIKey, store.TenantID, store.ID, *cfg.WarehouseID); err != nil {
			return nil, err
		}
	}

	// Resolve API keys before passing to carrier. Routes through the
	// carriersecrets.Store when wired (handles gsm:// + legacy inline),
	// otherwise falls back to the Encryptor-only path.
	apiKey, err := h.resolveCredential(carriersecrets.ForShippingAccount(ctx, cfg.Provider, store.TenantID, store.ID), cfg.APIKey)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipping_rates: resolve api_key failed", "err", err)
		}
		return nil, fmt.Errorf("shipping: connection quote failed")
	}
	secretKey, err := h.resolveCredential(ctx, cfg.SecretKey)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipping_rates: resolve secret_key failed", "err", err)
		}
		return nil, fmt.Errorf("shipping: connection quote failed")
	}

	// Lazy migration: if the stored references are legacy inline and
	// we're on a gcpsm-configured store, rewrite them as gsm://
	// references in the DB. MaybeRewrap is a no-op for refs that are
	// already gsm:// or empty.
	h.maybeRewrapRow(ctx, cfg, apiKey, secretKey)

	// Instantiate the carrier.
	carrier, err := shipping.NewCarrier(cfg.Provider, apiKey, secretKey, cfg.Mode)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipping_rates: carrier instantiation failed",
				"provider", cfg.Provider,
				"err", err)
		}
		return nil, fmt.Errorf("shipping: connection quote failed")
	}

	free := h.cartReachesFreeShipping(ctx, store.ID, req.Items, cfg.FreeShippingMin)

	// Allow tests to substitute a stub Carrier without a live provider or
	// an HTTPS test server. Nil override → use the resolved production
	// carrier.
	if h.carrierFactory != nil {
		if c2, ok := h.carrierFactory(cfg.Provider); ok {
			carrier = c2
		}
	}

	// Attempt to quote per fulfilling warehouse (#541): a variant's stock
	// can span warehouses since #177, and pricing from one fixed origin
	// under-quotes an order that will actually ship as more than one
	// parcel. Falls back to the single-origin path below — unchanged from
	// before #541 — whenever the split cannot be computed; see
	// buildOriginGroups for the exact conditions.
	if lineItems, splitErr := rateItemsToOriginLines(req.Items); splitErr != nil {
		if h.logger != nil {
			h.logger.Info("shipping_rates: split-origin quote unavailable, using single origin",
				"store_id", store.ID, "reason", splitErr.Error())
		}
	} else if groups, gErr := buildOriginGroups(ctx, h.db, h.warehouseRepo, store.ID, lineItems); gErr != nil {
		if h.logger != nil {
			h.logger.Info("shipping_rates: split-origin quote unavailable, using single origin",
				"store_id", store.ID, "reason", gErr.Error())
		}
	} else if len(groups) > 1 && cfg.Provider == "easyship" {
		return nil, nil
	} else if cfg.Provider == "shippit" && !shipsOnlyFrom(groups, cfg.WarehouseID) {
		// A Shippit account books from its one verified pickup address; an
		// order that ships from another warehouse could never get a label.
		return nil, nil
	} else if len(groups) > 1 {
		toAddr := shipping.Address{
			Line1:       req.ShipTo.Line1,
			City:        req.ShipTo.City,
			Region:      req.ShipTo.Region,
			PostalCode:  req.ShipTo.PostalCode,
			CountryCode: req.ShipTo.CountryCode,
		}
		combined, ferr := quoteSplitOrigins(ctx, carrier, toAddr, store.CurrencyCode, groups)
		if ferr != nil {
			if h.logger != nil {
				h.logger.Error("shipping_rates: carrier.GetRates failed (split origin)",
					"provider", cfg.Provider,
					"err", ferr)
			}
			return nil, fmt.Errorf("shipping: connection quote failed")
		}

		// Never offer a rate the store cannot charge in (#1007). Showing
		// "£178.95" beside an A$ total is confusing even when the maths
		// is right, and checkout refuses these anyway — so the buyer
		// would pick one and then be unable to pay.
		combined = h.dropForeignCurrencyRates(combined, store.CurrencyCode, cfg.Provider)

		result := make([]shippingRateResponse, 0, len(combined))
		for _, r := range combined {
			result = append(result, shippingRateResponse{
				Service:       shipping.EncodeSelection(cfg.Provider, r.CarrierID, r.Service),
				ServiceName:   rateServiceName(r),
				Provider:      cfg.Provider,
				Simulation:    shipping.IsSimulatedProvider(cfg.Provider) || (cfg.Provider == "easyship" && cfg.Mode == "test"),
				Carrier:       r.Carrier,
				Price:         carrierRatePrice(r.Price, cfg.HandlingFee, free).StringFixed(2),
				CurrencyCode:  r.CurrencyCode,
				EstimatedDays: r.EstimatedDays,
				ShipmentCount: len(groups),
			})
		}
		return result, nil
	}

	// Build origin address, preferring the store-level warehouses row over
	// the legacy warehouse_* columns it was copied from (#177, the read
	// half).
	fromAddr := h.resolveWarehouseAddress(ctx, cfg)

	// Build parcel items from request.
	parcels := make([]shipping.ParcelItem, 0, len(req.Items))
	for _, it := range req.Items {
		parcels = append(parcels, shipping.ParcelItem{
			Quantity:    it.Quantity,
			WeightGrams: it.WeightGrams,
			LengthCM:    it.LengthCM,
			WidthCM:     it.WidthCM,
			HeightCM:    it.HeightCM,
		})
	}

	if cfg.Provider == "easyship" {
		lines := make([]shipping.EasyshipLine, len(req.Items))
		for i, it := range req.Items {
			lines[i] = shipping.EasyshipLine{VariantID: it.VariantID, Quantity: it.Quantity}
		}
		parcels, err = shipping.EasyshipParcels(ctx, h.db, store.ID, store.CurrencyCode, cfg.Mode, cfg.DefaultParcelWeightGrams, lines)
		if err != nil {
			return nil, err
		}
	}
	// Call carrier for rates.
	rateReq := shipping.RateRequest{
		FromAddress: fromAddr,
		ToAddress: shipping.Address{
			Line1:       req.ShipTo.Line1,
			City:        req.ShipTo.City,
			Region:      req.ShipTo.Region,
			PostalCode:  req.ShipTo.PostalCode,
			CountryCode: req.ShipTo.CountryCode,
		},
		Items:        parcels,
		CurrencyCode: store.CurrencyCode,
	}

	rates, err := carrier.GetRates(ctx, rateReq)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("shipping_rates: carrier.GetRates failed",
				"provider", cfg.Provider,
				"err", err)
		}
		return nil, fmt.Errorf("shipping: connection quote failed")
	}

	// Same currency guard as the split-origin branch above (#1007).
	rates = h.dropForeignCurrencyRates(rates, store.CurrencyCode, cfg.Provider)

	// Apply handling fee and free-shipping threshold.
	result := make([]shippingRateResponse, 0, len(rates))
	for _, r := range rates {
		result = append(result, shippingRateResponse{
			Service:       shipping.EncodeSelection(cfg.Provider, r.CarrierID, r.Service),
			ServiceName:   rateServiceName(r),
			Provider:      cfg.Provider,
			Simulation:    shipping.IsSimulatedProvider(cfg.Provider) || (cfg.Provider == "easyship" && cfg.Mode == "test"),
			Carrier:       r.Carrier,
			Price:         carrierRatePrice(r.Price, cfg.HandlingFee, free).StringFixed(2),
			CurrencyCode:  r.CurrencyCode,
			EstimatedDays: r.EstimatedDays,
		})
	}

	return result, nil
}

// carrierRatePrice is what checkout will charge for a carrier rate: the
// quote plus the handling fee, or zero once the cart reaches the config's
// free-shipping minimum (as selectShippingPrice does).
func carrierRatePrice(quote, handlingFee decimal.Decimal, free bool) decimal.Decimal {
	if free {
		return decimal.Zero
	}
	return quote.Add(handlingFee)
}

// maybeRewrapRow rewrites legacy inline references on the
// shipping_carrier_configs row to gsm:// references. Safe to call
// every resolve — the Store's MaybeRewrap skips already-migrated
// refs. Persist failures only log; the read already succeeded.
func (h *ShippingRatesHandler) maybeRewrapRow(ctx context.Context, cfg carrierConfigRow, apiKey, secretKey string) {
	if shipping.IsManagedProvider(cfg.Provider) {
		return
	}
	if h.secretStore == nil || cfg.ID == "" || cfg.TenantID == "" {
		return
	}
	rw, ok := h.secretStore.(carriersecrets.Rewrapper)
	if !ok {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.APIKey, carriersecrets.Scope{
		TenantID: cfg.TenantID,
		Domain:   "shipping",
		Provider: cfg.Provider,
		Field:    "api_key",
	}, apiKey); changed {
		if err := h.db.WithContext(ctx).
			Table("shipping_carrier_configs").
			Where("id = ?", cfg.ID).
			Update("api_key_encrypted", newRef).Error; err != nil && h.logger != nil {
			h.logger.Warn("shipping_rates: rewrap api_key persist failed", "id", cfg.ID, "err", err)
		}
	}
	if cfg.SecretKey == "" {
		return
	}
	if newRef, changed := rw.MaybeRewrap(ctx, cfg.SecretKey, carriersecrets.Scope{
		TenantID: cfg.TenantID,
		Domain:   "shipping",
		Provider: cfg.Provider,
		Field:    "secret_key",
	}, secretKey); changed {
		if err := h.db.WithContext(ctx).
			Table("shipping_carrier_configs").
			Where("id = ?", cfg.ID).
			Update("secret_key_encrypted", newRef).Error; err != nil && h.logger != nil {
			h.logger.Warn("shipping_rates: rewrap secret_key persist failed", "id", cfg.ID, "err", err)
		}
	}
}

// resolveWarehouseAddress loads cfg's pickup address from the store-level
// warehouses row. #484 (the contract half of #177) removed the legacy
// warehouse_* column fallback: those columns are no longer read anywhere,
// which is what makes dropping them in a later migration safe.
//
// When cfg has no WarehouseID, or WarehouseID points at a row that no
// longer exists (the FK is ON DELETE SET NULL, so this is unlikely but not
// impossible), this returns the zero shipping.Address — same as a blank
// legacy address used to produce.
func (h *ShippingRatesHandler) resolveWarehouseAddress(ctx context.Context, cfg carrierConfigRow) shipping.Address {
	if cfg.WarehouseID == nil {
		return shipping.Address{}
	}
	wh, err := h.warehouseRepo.ByID(ctx, h.db, *cfg.WarehouseID)
	if err != nil {
		if h.logger != nil {
			h.logger.Warn("shipping_rates: carrier config's warehouse_id has no matching row",
				"provider", cfg.Provider, "warehouse_id", *cfg.WarehouseID, "err", err)
		}
		return shipping.Address{}
	}
	return shipping.Address{
		Name:        wh.Name,
		Line1:       wh.Line1,
		Line2:       wh.Line2,
		City:        wh.City,
		Region:      wh.Region,
		PostalCode:  wh.PostalCode,
		CountryCode: wh.CountryCode,
		Phone:       wh.Phone,
	}
}

// dropForeignCurrencyRates removes rates the store cannot charge in, and
// says so loudly.
//
// A carrier answering in a currency other than the one it was asked for
// is a misconfiguration at the carrier account, not something a shopper
// can fix — so this logs at ERROR with the provider named. Silence here
// is how £178.95 became A$178.95 on a live store (#1007).
func (h *ShippingRatesHandler) dropForeignCurrencyRates(
	rates []shipping.Rate, storeCurrency, provider string,
) []shipping.Rate {
	kept := ratesInCurrency(rates, storeCurrency)
	if len(kept) != len(rates) && h.logger != nil {
		h.logger.Error("shipping_rates: carrier quoted a currency this store cannot charge",
			"provider", provider,
			"store_currency", storeCurrency,
			"dropped", len(rates)-len(kept),
			"kept", len(kept))
	}
	return kept
}

func (h *ShippingRatesHandler) WithManagedShipping(catalog *shipping.ManagedCatalog) *ShippingRatesHandler {
	h.managed = catalog
	return h
}

// rateServiceName is the carrier's own "Carrier · Service" when it sends one.
func rateServiceName(r shipping.Rate) string {
	if r.Name != "" {
		return r.Name
	}
	return strings.ReplaceAll(r.Service, "_", " ")
}

// shipsOnlyFrom reports whether every parcel leaves from the given warehouse.
func shipsOnlyFrom(groups []originGroup, warehouseID *string) bool {
	if warehouseID == nil || len(groups) == 0 {
		return false
	}
	for _, g := range groups {
		if g.WarehouseID != *warehouseID {
			return false
		}
	}
	return true
}
