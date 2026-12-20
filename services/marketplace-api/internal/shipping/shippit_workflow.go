package shipping

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type ShippitHTTPError struct{ Status int }

func (e *ShippitHTTPError) Error() string {
	return fmt.Sprintf("shippit: provider returned HTTP %d", e.Status)
}

type ShippitCommand struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey"`
	TenantID       uuid.UUID `gorm:"type:uuid;not null"`
	StoreID        uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:shippit_order"`
	OrderID        uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:shippit_order"`
	ConfigID       uuid.UUID `gorm:"type:uuid;not null"`
	RequestHash    string    `gorm:"not null"`
	State          string    `gorm:"not null"`
	TrackingNumber string    `gorm:"not null;default:''"`
	UpdatedAt      time.Time
}

func (ShippitCommand) TableName() string { return "shippit_commands" }

type ShippitJournal struct {
	db  *gorm.DB
	cfg CarrierConfig
}

func (c *ShippitCarrier) WithJournal(db *gorm.DB, cfg CarrierConfig) *ShippitCarrier {
	c.journal = &ShippitJournal{db: db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)}), cfg: cfg}
	return c
}
func (j *ShippitJournal) prepare(ctx context.Context, in ShipmentRequest) (ShippitCommand, error) {
	id, err := uuid.Parse(in.OrderID)
	if err != nil || id == uuid.Nil {
		return ShippitCommand{}, errors.New("shippit: invalid order")
	}
	if j.cfg.ID == uuid.Nil || j.cfg.TenantID == uuid.Nil || j.cfg.StoreID == uuid.Nil {
		return ShippitCommand{}, errors.New("shippit: invalid journal scope")
	}
	data, err := json.Marshal(in)
	if err != nil {
		return ShippitCommand{}, errors.New("shippit: invalid shipment")
	}
	sum := sha256.Sum256(data)
	cmd := ShippitCommand{ID: uuid.New(), TenantID: j.cfg.TenantID, StoreID: j.cfg.StoreID, OrderID: id, ConfigID: j.cfg.ID, RequestHash: hex.EncodeToString(sum[:]), State: "new"}
	if err = j.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "store_id"}, {Name: "order_id"}}, DoNothing: true}).Create(&cmd).Error; err != nil {
		return cmd, errors.New("shippit: shipment journal unavailable")
	}
	cmd.ID = uuid.Nil
	if err = j.db.WithContext(ctx).Where("tenant_id=? AND store_id=? AND order_id=?", cmd.TenantID, cmd.StoreID, id).Take(&cmd).Error; err != nil {
		return cmd, errors.New("shippit: shipment journal unavailable")
	}
	if cmd.ConfigID != j.cfg.ID || cmd.RequestHash != hex.EncodeToString(sum[:]) {
		return cmd, errors.New("shippit: shipment request changed; review the existing operation")
	}
	return cmd, nil
}
func (j *ShippitJournal) move(ctx context.Context, cmd *ShippitCommand, state string) error {
	err := j.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&ShippitCommand{}).
			Where("id=? AND tenant_id=? AND store_id=? AND state=?", cmd.ID, j.cfg.TenantID, j.cfg.StoreID, cmd.State).
			Updates(map[string]any{"state": state, "tracking_number": cmd.TrackingNumber, "updated_at": time.Now()})
		if result.Error != nil || result.RowsAffected != 1 {
			return errors.New("transition not applied")
		}
		id := cmd.OrderID.String()
		return audit.NewRepository().Create(ctx, tx, &audit.Entry{
			TenantID: j.cfg.TenantID, StoreID: &j.cfg.StoreID, ActorType: audit.ActorSystem,
			Action: "shipment.shippit_transition", ResourceType: "order", ResourceID: &id,
			Severity: audit.SeverityInfo, Status: audit.StatusSuccess, Metadata: audit.Metadata{"from": cmd.State, "to": state},
		})
	})
	if err != nil {
		return errors.New("shippit: operation in progress or journal unavailable; review before retrying")
	}
	cmd.State = state
	return nil
}
func (c *ShippitCarrier) CreateShipment(ctx context.Context, in ShipmentRequest) (*Shipment, error) {
	if c.journal == nil {
		return nil, errors.New("shippit: durable shipment journal is required")
	}
	if in.CurrencyCode != "AUD" {
		return nil, errors.New("shippit: only AUD domestic shipments are supported")
	}
	if err := shippitAddressValid(in.ToAddress); err != nil {
		return nil, err
	}
	parcels, err := shippitParcels(in.Items)
	if err != nil {
		return nil, err
	}
	if _, err = mail.ParseAddress(in.ToAddress.Email); err != nil || strings.TrimSpace(in.ToAddress.Name) == "" {
		return nil, errors.New("shippit: recipient name and email are required")
	}
	connection, courier, service, err := DecodeSelection(in.Service)
	if err != nil || (connection != "shippit" || courier == "") || (service != "standard" && service != "express") || (courier != "" && !shippitID.MatchString(courier)) {
		return nil, errors.New("shippit: unsupported shipping selection")
	}
	cmd, err := c.journal.prepare(ctx, in)
	if err != nil {
		return nil, err
	}
	result := func() *Shipment {
		return &Shipment{ProviderShipmentID: cmd.TrackingNumber, TrackingNumber: cmd.TrackingNumber, Carrier: "shippit", Service: in.Service}
	}
	if cmd.State == "booked" {
		return result(), nil
	}
	if cmd.State == "creating" {
		return nil, errors.New("shippit: creation outcome unknown; reconciliation is required before another purchase")
	}
	if cmd.State == "booking" {
		order, err := c.order(ctx, cmd.TrackingNumber)
		if err != nil || (order.TrackingNumber == "" && (order.Invoice != in.OrderID || order.Reference != cmd.ID.String())) || order.ManifestID == 0 || order.Courier != courier || shippitStatus(order.Status) == "cancelled" {
			return nil, errors.New("shippit: booking outcome unknown; reconciliation is required")
		}
		if err = c.journal.move(ctx, &cmd, "booked"); err != nil {
			return nil, err
		}
		return result(), nil
	}
	if cmd.State == "new" {
		if err = c.VerifyOrigin(ctx, in.FromAddress); err != nil {
			return nil, err
		}
		if err = c.journal.move(ctx, &cmd, "creating"); err != nil {
			return nil, err
		}
		names := strings.Fields(in.ToAddress.Name)
		products := make([]map[string]any, 0, len(in.Items))
		for _, item := range in.Items {
			if title := strings.TrimSpace(item.Title); title != "" {
				products = append(products, map[string]any{"title": title, "sku": item.SKU, "quantity": item.Quantity})
			}
		}
		payload := map[string]any{"order": map[string]any{
			"courier_type": service, "courier_allocation": courier, "retailer_invoice": in.OrderID, "retailer_reference": cmd.ID.String(),
			"delivery_address": strings.TrimSpace(in.ToAddress.Line1 + " " + in.ToAddress.Line2), "delivery_suburb": in.ToAddress.City, "delivery_state": in.ToAddress.Region, "delivery_postcode": in.ToAddress.PostalCode, "delivery_country_code": "AU",
			"receiver_name": in.ToAddress.Name, "receiver_contact_number": in.ToAddress.Phone, "user_attributes": map[string]string{"email": in.ToAddress.Email, "first_name": names[0], "last_name": strings.Join(names[1:], " ")},
			"parcel_attributes": parcels, "product_attributes": products, "product_currency": "AUD", "validate": true, "suppress_communications": true,
		}}
		var order shippitOrder
		if err = c.request(ctx, http.MethodPost, "/orders", payload, &order); err != nil {
			return nil, errors.New("shippit: creation outcome requires review; do not create another order")
		}
		if !shippitID.MatchString(order.TrackingNumber) {
			return nil, errors.New("shippit: creation outcome requires reconciliation")
		}
		cmd.TrackingNumber = order.TrackingNumber
		if order.Courier != courier {
			if err = c.journal.move(ctx, &cmd, "allocation_mismatch"); err != nil {
				return nil, err
			}
			return nil, errors.New("shippit: courier allocation differs from the selected quote; review before booking")
		}
		if err = c.journal.move(ctx, &cmd, "created"); err != nil {
			return nil, err
		}
	}
	if cmd.State == "created" {
		if _, err = c.label(ctx, cmd.TrackingNumber, false); err != nil {
			return nil, fmt.Errorf("shippit: label not ready; retry the existing operation: %w", err)
		}
		if err = c.journal.move(ctx, &cmd, "labelled"); err != nil {
			return nil, err
		}
	}
	if cmd.State != "labelled" {
		return nil, errors.New("shippit: operation requires review")
	}
	if err = c.journal.move(ctx, &cmd, "booking"); err != nil {
		return nil, err
	}
	var bookings []struct {
		Success    bool   `json:"success"`
		OrderCount int    `json:"order_count"`
		ManifestID int64  `json:"manifest_id"`
		Courier    string `json:"courier_allocation"`
	}
	if err = c.request(ctx, http.MethodPost, "/book", map[string]any{"orders": []string{cmd.TrackingNumber}}, &bookings); err != nil {
		return nil, errors.New("shippit: booking outcome unknown; review the existing operation")
	}
	if len(bookings) != 1 || !bookings[0].Success || bookings[0].OrderCount != 1 || bookings[0].ManifestID == 0 || (courier != "" && bookings[0].Courier != courier) {
		return nil, errors.New("shippit: booking not confirmed; review the existing operation")
	}
	if err = c.journal.move(ctx, &cmd, "booked"); err != nil {
		return nil, err
	}
	return result(), nil
}

// FetchLabel refreshes expiring document links and downloads without forwarding the API key.
func (c *ShippitCarrier) FetchLabel(ctx context.Context, id string) ([]byte, string, error) {
	order, err := c.order(ctx, id)
	if err != nil {
		return nil, "", err
	}
	target, err := c.label(ctx, id, order.TrackingNumber == "")
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", errors.New("shippit: document unavailable")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, "", errors.New("shippit: document unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", errors.New("shippit: document unavailable")
	}
	const limit = 10 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit || !strings.HasPrefix(string(data), "%PDF-") {
		return nil, "", errors.New("shippit: invalid PDF document")
	}
	return data, "application/pdf", nil
}

var _ Carrier = (*ShippitCarrier)(nil)
var _ LabelFetcher = (*ShippitCarrier)(nil)
