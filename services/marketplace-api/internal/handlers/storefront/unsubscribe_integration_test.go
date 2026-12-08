//go:build integration

package storefront

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/mark8ly/marketplace-api/internal/campaign"
	"github.com/mark8ly/marketplace-api/internal/customer"
	"github.com/mark8ly/marketplace-api/internal/stores"
	"github.com/mark8ly/marketplace-api/pkg/testdb"
)

func postUnsubscribe(t *testing.T, h *UnsubscribeHandler, storeID uuid.UUID, token string) int {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"token":"`+token+`"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("store", &stores.Store{ID: storeID.String()})
	h.Unsubscribe(c)
	return w.Code
}

func TestIntegration_CampaignUnsubscribe(t *testing.T) {
	db := testdb.NewTx(t)
	tenantID, storeID, otherStore := uuid.New(), uuid.New(), uuid.New()
	testdb.SeedStore(t, db, tenantID, storeID)
	testdb.SeedStore(t, db, tenantID, otherStore)

	addr := uuid.NewString() + "@example.com"
	prof := customer.CustomerProfile{ID: uuid.New(), TenantID: tenantID, StoreID: storeID, Email: strings.ToUpper(addr), MarketingOptIn: true}
	require.NoError(t, db.Create(&prof).Error)
	camp := campaign.Campaign{ID: uuid.New(), TenantID: tenantID, StoreID: storeID, Name: "n", Type: campaign.TypeEmail, Status: campaign.StatusSent}
	require.NoError(t, db.Create(&camp).Error)
	rec := campaign.CampaignRecipient{ID: uuid.New(), TenantID: tenantID, CampaignID: camp.ID, CustomerEmail: addr, Status: "sent"}
	require.NoError(t, db.Create(&rec).Error)

	signer := campaign.NewUnsubscribeSigner("k")
	h := NewUnsubscribeHandler(db, signer, slog.New(slog.NewTextHandler(io.Discard, nil)))
	tok := signer.Token(rec.ID)

	optIn := func() bool {
		var p customer.CustomerProfile
		require.NoError(t, db.First(&p, "id = ?", prof.ID).Error)
		return p.MarketingOptIn
	}
	count := func() int {
		var c campaign.Campaign
		require.NoError(t, db.First(&c, "id = ?", camp.ID).Error)
		return c.Unsubscribed
	}

	// Another store's host can't use this store's token; forged tokens do nothing.
	require.Equal(t, 200, postUnsubscribe(t, h, otherStore, tok))
	require.Equal(t, 200, postUnsubscribe(t, h, storeID, campaign.NewUnsubscribeSigner("x").Token(rec.ID)))
	require.True(t, optIn())

	require.Equal(t, 200, postUnsubscribe(t, h, storeID, tok))
	require.False(t, optIn(), "case-insensitive email match on this store")
	require.Equal(t, 1, count())

	require.Equal(t, 200, postUnsubscribe(t, h, storeID, tok))
	require.Equal(t, 1, count(), "a repeat click is not counted twice")
}
