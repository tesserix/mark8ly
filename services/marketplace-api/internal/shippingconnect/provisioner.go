package shippingconnect

import (
	"context"
	"crypto/sha256"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Grant struct {
	ID          string    `gorm:"type:uuid;primaryKey"`
	TenantID    string    `gorm:"type:uuid;not null"`
	StoreID     string    `gorm:"type:uuid;not null"`
	WarehouseID string    `gorm:"type:uuid;not null"`
	ActorID     string    `gorm:"type:uuid;not null"`
	Mode        string    `gorm:"not null"`
	Status      string    `gorm:"not null"`
	ExpiresAt   time.Time `gorm:"not null"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (Grant) TableName() string { return "shipping_connection_grants" }

type Input struct {
	Easyship    bool   `json:"easyship,omitempty"`
	StripeField string `json:"stripe_field,omitempty"`
	TenantID    string `json:"tenant_id,omitempty"`
	StoreID     string `json:"store_id,omitempty"`
	GrantID     string `json:"grant_id"`
	APIKey      string `json:"api_key"`
}
type Output struct {
	Status string `json:"status,omitempty"`
	Error  string `json:"error,omitempty"`
	// Fields lists mismatched pickup-address fields for address_mismatch.
	Fields []string `json:"fields,omitempty"`
}

// verifyFailureCode turns a provider check error into a closed code the admin can explain.
func verifyFailureCode(err error) string {
	var status *shipping.ShippitHTTPError
	var mismatch *shipping.ShippitAddressMismatch
	switch {
	case errors.As(err, &mismatch):
		return "address_mismatch"
	case errors.As(err, &status) && (status.Status == 401 || status.Status == 403):
		return "key_rejected"
	case errors.As(err, &status):
		return "provider_unavailable"
	default:
		return "verification_failed"
	}
}

func mismatchFields(err error) []string {
	var mismatch *shipping.ShippitAddressMismatch
	if errors.As(err, &mismatch) {
		return mismatch.Fields
	}
	return nil
}

type OriginVerifier interface {
	VerifyOrigin(context.Context, shipping.Address) error
}
type Provisioner struct {
	db         *gorm.DB
	api        ParameterWriter
	stage      string
	fulfilment bool
	verify     func(string, string) (OriginVerifier, error)
}

func NewProvisioner(db *gorm.DB, api ParameterWriter, stage string, fulfilment bool, verify func(string, string) (OriginVerifier, error)) *Provisioner {
	return &Provisioner{db: db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)}), api: api, stage: stage, fulfilment: fulfilment, verify: verify}
}

// Connect accepts only a short-lived grant, never a caller-selected path or tenant.
func (p *Provisioner) Connect(ctx context.Context, in Input) Output {
	if _, err := uuid.Parse(in.GrantID); err != nil || in.Easyship || in.StripeField != "" || in.TenantID != "" || in.StoreID != "" || !ValidKey(in.APIKey) {
		return Output{Error: "invalid_request"}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var grant Grant
	err := p.db.WithContext(ctx).Where("id=?", in.GrantID).Take(&grant).Error
	if err != nil {
		return Output{Error: "invalid_grant"}
	}
	if grant.Status == "verified" || grant.Status == "ready" {
		return Output{Status: grant.Status}
	}
	if grant.Status != "pending" || !grant.ExpiresAt.After(time.Now()) {
		return Output{Error: "grant_unavailable"}
	}
	scope := Scope{TenantID: grant.TenantID, StoreID: grant.StoreID, WarehouseID: grant.WarehouseID, Generation: grant.ID, Mode: grant.Mode}
	if _, err = scope.Parameter(p.stage); err != nil {
		return Output{Error: "invalid_grant"}
	}
	var wh warehouse.Warehouse
	if !p.authorized(ctx, grant) || p.db.WithContext(ctx).Where("id=? AND tenant_id=? AND store_id=? AND archived_at IS NULL", grant.WarehouseID, grant.TenantID, grant.StoreID).Take(&wh).Error != nil || wh.CountryCode != "AU" {
		return Output{Error: "invalid_grant"}
	}
	claimed := p.db.WithContext(ctx).Model(&Grant{}).Where("id=? AND status='pending' AND expires_at>NOW()", grant.ID).Update("status", "verifying")
	if claimed.Error != nil || claimed.RowsAffected != 1 {
		return Output{Error: "grant_unavailable"}
	}
	failure := func(code string) Output {
		p.db.WithContext(ctx).Model(&Grant{}).Where("id=?", grant.ID).Update("status", code)
		return Output{Error: code}
	}
	verifier, err := p.verify(in.APIKey, grant.Mode)
	if err != nil {
		log.Printf("shippit connect: grant %s: verification_failed: %v", grant.ID, err)
		return failure("verification_failed")
	}
	if err = verifier.VerifyOrigin(ctx, shipping.Address{Line1: wh.Line1, Line2: wh.Line2, City: wh.City, Region: wh.Region, PostalCode: wh.PostalCode, CountryCode: wh.CountryCode}); err != nil {
		code := verifyFailureCode(err)
		// Errors carry an HTTP status or mismatched field names only, never the key or an address.
		log.Printf("shippit connect: grant %s: %s: %v", grant.ID, code, err)
		return Output{Error: failure(code).Error, Fields: mismatchFields(err)}
	}
	var count int64
	if err = p.db.WithContext(ctx).Model(&shipping.CarrierConfig{}).Where("tenant_id=? AND store_id=? AND provider='shippit'", grant.TenantID, grant.StoreID).Count(&count).Error; err != nil {
		return failure("storage_failed")
	}
	if count != 0 {
		return failure("already_connected")
	}
	// Reserve a verified key before the external write. The unique index
	// arbitrates concurrent claims, including across separate tenants. Keep
	// the reservation if the outcome of a write is unclear.
	fingerprint := sha256.Sum256([]byte("mark8ly/shippit/key/v1\x00" + in.APIKey))
	err = p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Older connections must be reconciled before adding a second store.
		var legacy bool
		if e := tx.Raw(`SELECT EXISTS (SELECT 1 FROM shipping_carrier_configs c
			WHERE c.provider='shippit' AND c.mode=? AND NOT EXISTS (
				SELECT 1 FROM shipping_connection_grants g WHERE g.id=c.id AND g.tenant_id=c.tenant_id
				AND g.store_id=c.store_id AND g.key_fingerprint IS NOT NULL))`, grant.Mode).Scan(&legacy).Error; e != nil {
			return e
		}
		if legacy {
			return errors.New("existing connection needs review")
		}
		result := tx.Model(&Grant{}).Where("id=? AND tenant_id=? AND store_id=? AND status='verifying' AND key_fingerprint IS NULL", grant.ID, grant.TenantID, grant.StoreID).UpdateColumn("key_fingerprint", fingerprint[:])
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("credential claim unavailable")
		}
		return nil
	})
	if err != nil {
		return failure("credential_unavailable")
	}
	// This generation is immutable. A DB failure after SSM success is retained for reconciliation.
	ref, err := WriteKey(ctx, p.api, p.stage, scope, in.APIKey)
	if err != nil {
		return failure("reconciliation_required")
	}
	state := "verified"
	if p.fulfilment {
		state = "ready"
	}
	err = p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current warehouse.Warehouse
		if err := tx.Where("id=? AND tenant_id=? AND store_id=? AND archived_at IS NULL", wh.ID, wh.TenantID, wh.StoreID).Take(&current).Error; err != nil {
			return err
		}
		if current.Line1 != wh.Line1 || current.Line2 != wh.Line2 || current.City != wh.City || current.Region != wh.Region || current.PostalCode != wh.PostalCode || current.CountryCode != wh.CountryCode || !p.authorized(ctx, grant) {
			return errors.New("scope changed")
		}
		tenantID, _ := uuid.Parse(grant.TenantID)
		storeID, _ := uuid.Parse(grant.StoreID)
		whID, _ := uuid.Parse(grant.WarehouseID)
		cfg := shipping.CarrierConfig{ID: uuid.MustParse(grant.ID), TenantID: tenantID, StoreID: storeID, Provider: "shippit", APIKey: ref, Mode: grant.Mode, Enabled: p.fulfilment, WarehouseID: &whID, DefaultParcelWeightGrams: 500}
		if err := tx.Create(&cfg).Error; err != nil {
			return err
		}
		return tx.Model(&Grant{}).Where("id=? AND status='verifying'", grant.ID).Update("status", state).Error
	})
	if err != nil {
		return failure("reconciliation_required")
	}
	return Output{Status: state}
}
func (p *Provisioner) authorized(ctx context.Context, g Grant) bool {
	var stores int64
	if p.db.WithContext(ctx).Table("stores").Where("id=? AND tenant_id=? AND country_code='AU'", g.StoreID, g.TenantID).Count(&stores).Error != nil || stores != 1 {
		return false
	}
	var count int64
	return p.db.WithContext(ctx).Table("tenant_members").Where("tenant_id=? AND user_id=? AND role='owner'", g.TenantID, g.ActorID).Count(&count).Error == nil && count > 0
}
