package admin

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

func TestSupportedProviders_EasyshipOnlyInTestedCountriesWithMode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	carriers := map[string][]string{"GB": {"shipengine"}, "IN": {"delhivery"}, "AU": {"shipengine", "shippit"}, "US": {"shipengine"}}
	for _, mode := range []string{"test", "live"} {
		for code, existing := range carriers {
			got := supportedFor(t, code, existing, mode)
			want := code == "GB"
			if n := countOf(got.ShippingCarriers, "easyship"); n != map[bool]int{true: 1, false: 0}[want] {
				t.Errorf("%s/%s: easyship offered %d times (%v)", mode, code, n, got.ShippingCarriers)
			}
			// Where Easyship is offered its mode must go with it: without it the form falls back
			// to test, which production rejects.
			if wantMode := map[bool]string{true: mode, false: ""}[want]; got.EasyshipMode != wantMode {
				t.Errorf("%s/%s: easyship_mode = %q, want %q", mode, code, got.EasyshipMode, wantMode)
			}
		}
	}
}

func countOf(list []string, v string) (n int) {
	for _, x := range list {
		if x == v {
			n++
		}
	}
	return n
}

func supportedFor(t *testing.T, code string, carriers []string, mode string) supportedProvidersResponse {
	t.Helper()
	{
		repo := oneCountry{country.SupportedCountry{CountryCode: code, Name: code, CurrencyCode: "XXX",
			ShippingCarriers: pq.StringArray(carriers)}}
		h := NewSettingsMetaHandler(repo, slog.New(slog.NewTextHandler(io.Discard, nil))).WithEasyship(true, mode)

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
		return body.Data
	}
}
