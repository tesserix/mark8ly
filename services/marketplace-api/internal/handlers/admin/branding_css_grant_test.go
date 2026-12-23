package admin_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/branding"
	"github.com/mark8ly/marketplace-api/internal/handlers/admin"
	"github.com/mark8ly/marketplace-api/internal/plangate"
	"github.com/mark8ly/marketplace-api/internal/subscription"
)

type cssPlanRepo struct {
	subscription.Repository
	plan subscription.SubscriptionPlan
}

func (r cssPlanRepo) GetByStoreID(context.Context, *gorm.DB, uuid.UUID, uuid.UUID) (*subscription.StoreSubscription, error) {
	return &subscription.StoreSubscription{Plan: r.plan}, nil
}

func TestBrandingCSSGrant(t *testing.T) {
	tenant, store := uuid.New(), uuid.New()
	grant := tenant.String() + ":" + store.String()
	for _, tc := range []struct {
		name, config  string
		tenant, store uuid.UUID
		plan          subscription.SubscriptionPlan
		status        int
	}{
		{"granted store", grant, tenant, store, subscription.PlanStarter, 200},
		{"sibling", grant, tenant, uuid.New(), subscription.PlanStarter, 403},
		{"other tenant", grant, uuid.New(), store, subscription.PlanStarter, 403},
		{"no grant", "", tenant, store, subscription.PlanStarter, 403},
		{"invalid", "*", tenant, store, subscription.PlanTrial, 403},
		{"paid plan", "", tenant, store, subscription.PlanStudio, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &recordingBrandingRepo{}
			h := admin.NewBrandingHandler(branding.NewService(branding.ServiceConfig{Repo: repo}), slog.New(slog.NewTextHandler(io.Discard, nil)))
			h.SetPlanResolver(plangate.NewPlanResolver(nil, cssPlanRepo{plan: tc.plan}))
			h.SetCustomCSSGrant(tc.config)
			r := gin.New()
			r.PUT("/:storeId", func(c *gin.Context) { c.Set("tenant_id", tc.tenant.String()); h.Update(c) })
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/"+tc.store.String(), strings.NewReader(`{"custom_css":"p { color: navy; }"}`)))
			require.Equal(t, tc.status, w.Code, w.Body.String())
			if tc.status == 200 {
				require.NotNil(t, repo.upserted.CustomCSS)
			} else {
				require.Nil(t, repo.upserted)
			}
		})
	}
}
