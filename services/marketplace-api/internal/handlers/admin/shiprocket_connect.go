package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/crypto"
	"github.com/mark8ly/marketplace-api/internal/shipping"
	"github.com/mark8ly/marketplace-api/internal/warehouse"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The scope is authenticated inside the GCM envelope. Reject moved ciphertext
// before sending either field to the provider.
func readShiprocketField(enc *crypto.AESEncryptor, ciphertext, scope string) (string, bool) {
	value, err := enc.Decrypt(ciphertext)
	field, ok := strings.CutPrefix(value, scope)
	if err != nil || !ok || field == "" {
		return "", false
	}
	return field, true
}

func verifyShiprocketPickup(ctx context.Context, email, password string, a shipping.Address) error {
	carrier, err := shipping.NewShiprocketCarrier(email, password)
	if err != nil {
		return err
	}
	return carrier.VerifyPickup(ctx, a)
}

// ConnectShiprocket is owner-only. Verification cannot activate live bookings.
func (h *ShippingSettingsHandler) ConnectShiprocket(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	store := credentialStore(c)
	if store == nil {
		return
	}
	if h.manualDelivery || !h.managed.ShiprocketPilotEnabled() || store.CountryCode != "IN" || store.CurrencyCode != "INR" {
		c.AbortWithStatus(404)
		return
	}
	enc, ok := h.encryptor.(*crypto.AESEncryptor)
	if !ok || enc == nil {
		c.AbortWithStatus(503)
		return
	}
	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id"`
		Email       string    `json:"email"`
		Password    string    `json:"password"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	dec.DisallowUnknownFields()
	if c.ContentType() != "application/json" || dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF || req.WarehouseID == uuid.Nil || (req.Email == "") != (req.Password == "") || len(req.Email) > 254 || len(req.Password) > 1024 {
		c.AbortWithStatus(400)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 24*time.Second)
	defer cancel()
	db := h.db.WithContext(ctx)
	var wh warehouse.Warehouse
	if db.Where("id=? AND tenant_id=? AND store_id=? AND country_code='IN' AND archived_at IS NULL", req.WarehouseID, store.TenantID, store.ID).Take(&wh).Error != nil {
		c.AbortWithStatus(400)
		return
	}
	var row ShippingCarrierConfigRow
	err := db.Where("tenant_id=? AND store_id=? AND provider='shiprocket'", store.TenantID, store.ID).Take(&row).Error
	create := errors.Is(err, gorm.ErrRecordNotFound)
	if err != nil && !create {
		c.AbortWithStatus(503)
		return
	}
	if row.IsActive {
		c.AbortWithStatus(409)
		return
	}
	scope := "shiprocket/v1/" + store.TenantID + "/" + store.ID + "/"
	recheck := req.Email == ""
	if recheck {
		var valid bool
		req.Email, ok = readShiprocketField(enc, row.APIKeyEncrypted, scope+"email/")
		req.Password, valid = readShiprocketField(enc, row.SecretKeyEncrypted, scope+"password/")
		if !ok || !valid {
			c.AbortWithStatus(409)
			return
		}
	}
	verify := h.verifyShiprocket
	if verify == nil {
		verify = verifyShiprocketPickup
	}
	if verify(ctx, req.Email, req.Password, shipping.Address{Line1: wh.Line1, Line2: wh.Line2, City: wh.City, CountryCode: wh.CountryCode, PostalCode: wh.PostalCode}) != nil {
		c.AbortWithStatus(422)
		return
	}
	if !recheck {
		email, e1 := enc.Encrypt(scope + "email/" + req.Email)
		password, e2 := enc.Encrypt(scope + "password/" + req.Password)
		if e1 != nil || e2 != nil {
			c.AbortWithStatus(503)
			return
		}
		row.APIKeyEncrypted = email
		row.SecretKeyEncrypted = password
	}
	row.WarehouseID = &req.WarehouseID
	var result *gorm.DB
	if create {
		row.TenantID = uuid.MustParse(store.TenantID)
		row.StoreID = uuid.MustParse(store.ID)
		row.Provider = "shiprocket"
		row.Mode = "live"
		result = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	} else {
		result = db.Model(&row).Where("tenant_id=? AND store_id=? AND provider='shiprocket' AND updated_at=? AND NOT is_active", store.TenantID, store.ID, row.UpdatedAt).Updates(map[string]any{"warehouse_id": req.WarehouseID, "api_key_encrypted": row.APIKeyEncrypted, "secret_key_encrypted": row.SecretKeyEncrypted, "updated_at": time.Now().UTC()})
	}
	if result.Error != nil {
		c.AbortWithStatus(503)
		return
	}
	if result.RowsAffected != 1 {
		c.AbortWithStatus(409)
		return
	}
	c.JSON(200, gin.H{"data": gin.H{"state": "verified"}})
}
