//go:build integration

package shipping

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/mark8ly/marketplace-api/internal/audit"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestShippitWorkflowPersistsBeforePurchaseAndReplaysWithoutDuplicateBooking(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&ShippitCommand{}))
	var creates, books atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/merchant":
			_, _ = w.Write([]byte(`{"response":{"address_1":"1 Example Street","suburb":"Melbourne","state":"VIC","postcode":"3000","country_code":"AU"}}`))
		case "/orders":
			creates.Add(1)
			var input struct {
				Order struct {
					Courier  string `json:"courier_allocation"`
					Products []struct {
						Title    string
						SKU      string
						Quantity int
					} `json:"product_attributes"`
				} `json:"order"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&input))
			require.Equal(t, "CouriersPlease", input.Order.Courier)
			if assert.Len(t, input.Order.Products, 1) {
				product := input.Order.Products[0]
				assert.Equal(t, "Demo mug", product.Title)
				assert.Equal(t, "MUG", product.SKU)
				assert.Equal(t, 2, product.Quantity)
			}
			var cmd ShippitCommand
			require.NoError(t, db.Where("state='creating'").Take(&cmd).Error)
			_, _ = w.Write([]byte(`{"response":{"tracking_number":"PPsynthetic","courier_allocation":"CouriersPlease"}}`))
		case "/orders/PPsynthetic/label":
			_, _ = w.Write([]byte(`{"response":{"qualified_url":"https://shippit-staging.s3.amazonaws.com/uploads/label/test.pdf"}}`))
		case "/book":
			books.Add(1)
			_, _ = w.Write([]byte(`{"response":[{"success":true,"order_count":1,"manifest_id":42,"courier_allocation":"CouriersPlease"}]}`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	cfg := CarrierConfig{ID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New(), Provider: "shippit"}
	c, _ := NewShippitCarrier("synthetic-key", "test", nil)
	c.baseURL = server.URL
	c.WithJournal(db, cfg)
	req := shippitRateRequest()
	req.Items[0].Title = "Demo mug"
	req.Items[0].SKU = "MUG"
	in := ShipmentRequest{OrderID: uuid.NewString(), FromAddress: req.FromAddress, ToAddress: req.ToAddress, Items: req.Items, Service: EncodeSelection("shippit", "CouriersPlease", "standard"), CurrencyCode: "AUD"}
	in.ToAddress.Name = "Synthetic recipient"
	in.ToAddress.Email = "synthetic@example.com"
	first, err := c.CreateShipment(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, "PPsynthetic", first.TrackingNumber)
	second, err := c.CreateShipment(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.EqualValues(t, 1, creates.Load())
	require.EqualValues(t, 1, books.Load())
	var rows []audit.Entry
	require.NoError(t, db.Where("tenant_id=? AND store_id=? AND resource_id=?", cfg.TenantID, cfg.StoreID, in.OrderID).Find(&rows).Error)
	require.Len(t, rows, 5)
	for _, row := range rows {
		require.Equal(t, "shipment.shippit_transition", row.Action)
		require.Len(t, row.Metadata, 2)
		require.Contains(t, row.Metadata, "from")
		require.Contains(t, row.Metadata, "to")
		require.Nil(t, row.ActorEmail)
	}
	in.Items[0].Quantity++
	_, err = c.CreateShipment(t.Context(), in)
	require.ErrorContains(t, err, "changed")
	require.EqualValues(t, 1, creates.Load())
}
func TestShippitCreateTimeoutCannotCreateSecondRemoteOrder(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&ShippitCommand{}))
	var creates atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/merchant" {
			_, _ = w.Write([]byte(`{"response":{"address_1":"1 Example Street","suburb":"Melbourne","state":"VIC","postcode":"3000","country_code":"AU"}}`))
			return
		}
		creates.Add(1)
		w.WriteHeader(500)
	}))
	t.Cleanup(server.Close)
	c, _ := NewShippitCarrier("synthetic-key", "test", nil)
	c.baseURL = server.URL
	c.WithJournal(db, CarrierConfig{ID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()})
	req := shippitRateRequest()
	in := ShipmentRequest{OrderID: uuid.NewString(), FromAddress: req.FromAddress, ToAddress: req.ToAddress, Items: req.Items, Service: EncodeSelection("shippit", "CouriersPlease", "standard"), CurrencyCode: "AUD"}
	in.ToAddress.Name = "Synthetic"
	in.ToAddress.Email = "synthetic@example.com"
	_, err := c.CreateShipment(t.Context(), in)
	require.Error(t, err)
	_, err = c.CreateShipment(t.Context(), in)
	require.ErrorContains(t, err, "reconciliation")
	require.EqualValues(t, 1, creates.Load())
}

// Each fixture owns a rollback schema and is safe against a fully migrated local DB.
func shippitTestTx(t *testing.T) *gorm.DB {
	t.Helper()
	db := testdb.NewTx(t)
	name := "shippit_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	require.NoError(t, db.Exec("CREATE SCHEMA "+name).Error)
	require.NoError(t, db.Exec("SET LOCAL search_path TO "+name).Error)
	require.NoError(t, db.AutoMigrate(&audit.Entry{}))
	return db
}

func TestShippitMismatchNeverBecomesBookable(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&ShippitCommand{}))
	// Even a transient "created" state would let a second worker purchase this courier.
	require.NoError(t, db.Exec("ALTER TABLE shippit_commands ADD CHECK (state <> 'created')").Error)
	var creates atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/merchant":
			_, _ = w.Write([]byte(`{"response":{"address_1":"1 Example Street","suburb":"Melbourne","state":"VIC","postcode":"3000","country_code":"AU"}}`))
		case "/orders":
			creates.Add(1)
			_, _ = w.Write([]byte(`{"response":{"tracking_number":"PPsynthetic","courier_allocation":"OtherCourier"}}`))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	c, err := NewShippitCarrier("synthetic-key", "test", nil)
	require.NoError(t, err)
	c.baseURL = server.URL
	c.WithJournal(db, CarrierConfig{ID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()})
	req := shippitRateRequest()
	in := ShipmentRequest{OrderID: uuid.NewString(), FromAddress: req.FromAddress, ToAddress: req.ToAddress, Items: req.Items, Service: EncodeSelection("shippit", "CouriersPlease", "standard"), CurrencyCode: "AUD"}
	in.ToAddress.Name = "Synthetic"
	in.ToAddress.Email = "synthetic@example.com"
	_, err = c.CreateShipment(t.Context(), in)
	require.ErrorContains(t, err, "courier allocation differs")
	_, err = c.CreateShipment(t.Context(), in)
	require.ErrorContains(t, err, "requires review")
	var cmd ShippitCommand
	require.NoError(t, db.Take(&cmd).Error)
	require.Equal(t, "allocation_mismatch", cmd.State)
	require.Equal(t, "PPsynthetic", cmd.TrackingNumber)
	require.EqualValues(t, 1, creates.Load())
}
