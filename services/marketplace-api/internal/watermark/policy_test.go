package watermark

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/mark8ly/marketplace-api/internal/branding"
	"github.com/mark8ly/marketplace-api/internal/product"
	"github.com/mark8ly/marketplace-api/internal/stores"
)

func TestNilPolicyIsOff(t *testing.T) {
	var p *Policy
	m := product.Media{ID: "x", URL: "https://storage.googleapis.com/b/k.jpg", StorageKey: "k.jpg", MediaType: "image"}
	require.Equal(t, m.URL, p.MediaURL(m))
	require.Equal(t, "https://cdn.example.com/k.jpg", p.MockupURL("f", "k.jpg", "https://cdn.example.com/"))
	require.Equal(t, "off", p.Tag())
	require.Equal(t, "", p.VersionFor("k.jpg"))
}

func TestPolicyOnRoutesImages(t *testing.T) {
	b := &branding.StoreBranding{WatermarkEnabled: true, WatermarkMark: "name", WatermarkPlacement: "centre", WatermarkSize: "medium", WatermarkOpacity: 40}
	p := NewPolicy(b, "Sugarcoat")
	m := product.Media{ID: "6f1c2d3e-4a5b-4c6d-8e7f-901234567890", URL: "u", StorageKey: "k.jpg", MediaType: "image"}
	want := RoutePath(KindProduct, m.ID, Version(SettingsFrom(b), EffectiveMark(b, "Sugarcoat"), "k.jpg"))
	require.Equal(t, want, p.MediaURL(m))
	require.Equal(t, RoutePath(KindMockup, "f", p.VersionFor("m.jpg")), p.MockupURL("f", "m.jpg", "https://cdn"))
	require.Equal(t, p.VersionFor(""), p.Tag())
	require.NotEqual(t, "off", p.Tag())
}

func TestLoadPolicyReturnsDBError(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=127.0.0.1 port=1 user=x dbname=x sslmode=disable connect_timeout=1"),
		&gorm.Config{DisableAutomaticPing: true})
	require.NoError(t, err)
	p, err := LoadPolicy(context.Background(), db, &stores.Store{ID: "11111111-1111-4111-8111-111111111111"})
	require.Error(t, err)
	require.Nil(t, p)
}
