//go:build integration

package order_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/order"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

// Each Lambda invocation can use a fresh database connection; with a cached
// sequence every new connection skipped ahead (orders 00001, 00051, 00101).
// Invoice numbers come from order numbers and must stay consecutive.
func TestNextDocumentNumber_ConsecutiveAcrossConnections(t *testing.T) {
	ctx := context.Background()
	db := testdb.NewDB(t, "orders")
	storeID := uuid.New()
	seedStore(t, db, storeID)

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, kind := range []string{"order", "order", "order", "return", "return"} {
		sqlDB.SetMaxIdleConns(0) // force a new connection for every call
		var n int64
		if err := db.Transaction(func(tx *gorm.DB) error {
			var e error
			n, e = order.NextDocumentNumber(ctx, tx, storeID, kind)
			return e
		}); err != nil {
			t.Fatal(err)
		}
		got = append(got, n)
	}
	want := []int64{1, 2, 3, 1, 2}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("numbers %v, want %v", got, want)
		}
	}
}
