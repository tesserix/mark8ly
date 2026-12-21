package admin

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/mark8ly/marketplace-api/internal/country"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

type oneCountry struct{ c country.SupportedCountry }

func (r oneCountry) ListActive(context.Context) ([]country.SupportedCountry, error) {
	return []country.SupportedCountry{r.c}, nil
}
func (r oneCountry) GetByCode(context.Context, string) (*country.SupportedCountry, error) {
	c := r.c
	return &c, nil
}

func TestSupportedProviders_EasyshipOnlyInTestedCountries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for code, want := range map[string]bool{"GB": true, "IN": false, "AU": false} {
		repo := oneCountry{country.SupportedCountry{CountryCode: code, Name: code, CurrencyCode: "XXX",
			ShippingCarriers: pq.StringArray{"shipengine"}}}
		h := NewSettingsMetaHandler(repo, slog.New(slog.NewTextHandler(io.Discard, nil))).WithEasyship(true, "test")

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/settings/supported-providers", nil)
		c.Set("store", &stores.Store{ID: uuid.NewString(), TenantID: uuid.NewString(), CountryCode: code})
		h.GetSupportedProviders(c)

		var body struct {
			Data supportedProvidersResponse `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: %v (%s)", code, err, w.Body.String())
		}
		if got := slices.Contains(body.Data.ShippingCarriers, "easyship"); got != want {
			t.Errorf("%s: easyship offered = %v, want %v", code, got, want)
		}
		if got := body.Data.EasyshipMode != ""; got != want {
			t.Errorf("%s: easyship_mode set = %v, want %v", code, got, want)
		}
	}
}
