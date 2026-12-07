package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/auth"
	"github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/giftcard"
)

const testGiftCode = "ABCDEFGHJKLMNPQRSTUVWXYZ23"

// oneCardRepo serves a single card from memory; every other method panics.
type oneCardRepo struct {
	giftcard.Repository
	gc giftcard.GiftCard
}

func (r oneCardRepo) ListByStore(context.Context, *gorm.DB, uuid.UUID, uuid.UUID, *giftcard.GiftCardStatus, int, int) ([]giftcard.GiftCard, int64, error) {
	return []giftcard.GiftCard{r.gc}, 1, nil
}

func (r oneCardRepo) GetByID(context.Context, *gorm.DB, uuid.UUID, uuid.UUID) (*giftcard.GiftCard, error) {
	gc := r.gc
	return &gc, nil
}

func (oneCardRepo) ListTransactions(context.Context, *gorm.DB, uuid.UUID) ([]giftcard.Transaction, error) {
	return nil, nil
}

// giftCardCodes GETs the list and the detail through the real web or mobile
// route chain as a caller holding role, and returns every code field seen.
func giftCardCodes(t *testing.T, mobile bool, role authz.Role) []string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	userID, tenantID, storeID, cardID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.New()
	fga := authz.NewFakeClient()
	fga.Grant(userID, role, tenantID)

	svc := giftcard.NewService(nil, oneCardRepo{gc: giftcard.GiftCard{ID: cardID, Code: testGiftCode, Status: giftcard.StatusActive}}, nil)
	deps := Deps{
		GiftCardHandler:  NewGiftCardHandler(svc, fga, nil),
		AuthzMiddleware:  authz.NewMiddleware(fga, nil),
		StoresMiddleware: func(c *gin.Context) { c.Next() },
	}
	r := gin.New()
	prefix := "/api/v1/admin"
	if mobile {
		prefix = "/api/v1/mobile/admin"
		RegisterAdminMobile(r.Group("/api/v1"), MobileDeps{
			Deps:                    deps,
			TokenVerifier:           &auth.FakeVerifier{UserID: userID},
			TenantMembershipChecker: fga,
		})
	} else {
		RegisterAdmin(r.Group("/api/v1"), deps)
	}

	var codes []string
	for _, path := range []string{"/gift-cards", "/gift-cards/" + cardID.String()} {
		req := httptest.NewRequest(http.MethodGet, prefix+"/stores/"+storeID+path, nil)
		req.Header.Set("X-User-Id", userID)
		req.Header.Set("X-Tenant-Id", tenantID)
		req.Header.Set(auth.ActingTenantHeader, tenantID)
		req.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, "GET %s: %s", path, w.Body.String())

		var body struct {
			Data json.RawMessage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		var cards []AdminGiftCardResponse
		if strings.HasPrefix(string(body.Data), "[") {
			require.NoError(t, json.Unmarshal(body.Data, &cards))
		} else {
			var one AdminGiftCardResponse
			require.NoError(t, json.Unmarshal(body.Data, &one))
			cards = append(cards, one)
		}
		require.Len(t, cards, 1, "GET %s", path)
		codes = append(codes, cards[0].Code, cards[0].CodeDisplay)
	}
	return codes
}

// A viewer must never receive a redeemable gift card code (owner rule,
// 2026-12-07): only the last four characters, on web and mobile alike.
func TestViewerSeesOnlyMaskedGiftCardCodes(t *testing.T) {
	for _, mobile := range []bool{false, true} {
		for _, code := range giftCardCodes(t, mobile, authz.RoleViewer) {
			require.Equal(t, "••••-••••-YZ23", code, "mobile=%v", mobile)
		}
	}
}

func TestStaffSeesFullGiftCardCodes(t *testing.T) {
	for _, mobile := range []bool{false, true} {
		codes := giftCardCodes(t, mobile, authz.RoleStaff)
		for i := 0; i < len(codes); i += 2 {
			require.Equal(t, testGiftCode, codes[i], "mobile=%v", mobile)
			require.Equal(t, giftcard.FormatCodeDisplay(testGiftCode), codes[i+1], "mobile=%v", mobile)
		}
	}
}
