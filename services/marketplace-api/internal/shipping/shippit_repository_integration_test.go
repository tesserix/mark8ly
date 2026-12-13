//go:build integration

package shipping

import (
	"github.com/google/uuid"

	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"testing"
)

func TestShippitShipmentReplayUsesExistingLocalRecord(t *testing.T) {
	db := shippitTestTx(t)
	require.NoError(t, db.AutoMigrate(&ShipmentRecord{}))
	require.NoError(t, db.Exec(`CREATE UNIQUE INDEX shippit_remote_identity ON shipments(store_id,carrier,tracking_number) WHERE carrier='shippit'`).Error)
	repo := NewRepository(db)
	first := ShipmentRecord{ID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New(), OrderID: uuid.New(), Carrier: "shippit", TrackingNumber: "PPsynthetic", Service: "standard", Status: "pending", ShipFrom: datatypes.JSON(`{}`), ShipTo: datatypes.JSON(`{}`)}
	require.NoError(t, repo.CreateShipment(t.Context(), &first))
	second := first
	second.ID = uuid.New()
	require.NoError(t, repo.CreateShipment(t.Context(), &second))
	require.Equal(t, first.ID, second.ID)
	var count int64
	require.NoError(t, db.Model(&ShipmentRecord{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}
