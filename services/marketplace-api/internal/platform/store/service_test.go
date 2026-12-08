package store

import (
	"context"
	"encoding/json"
	"testing"

	apperrors "github.com/mark8ly/marketplace-api/internal/platform/pkg/errors"
	"gorm.io/gorm"
)

type fakeStoreRepo struct {
	existing    []Store
	updatePatch map[string]any
	updateResp  *Store
}

func (f *fakeStoreRepo) CreateInTx(ctx context.Context, tx *gorm.DB, s *Store) error {
	return nil
}

func (f *fakeStoreRepo) Create(ctx context.Context, s *Store) error { return nil }

func (f *fakeStoreRepo) GetByID(ctx context.Context, id string) (*Store, error) {
	return &Store{ID: id}, nil
}

func (f *fakeStoreRepo) GetBySlug(ctx context.Context, slug string) (*Store, error) {
	return &Store{Slug: slug}, nil
}

func (f *fakeStoreRepo) ListByTenant(ctx context.Context, tenantID string) ([]Store, error) {
	return f.existing, nil
}

func (f *fakeStoreRepo) SlugExists(ctx context.Context, slug string) (bool, error) {
	return false, nil
}

func (f *fakeStoreRepo) UpdateEditable(ctx context.Context, id string, patch map[string]any) (*Store, error) {
	f.updatePatch = patch
	if f.updateResp != nil {
		return f.updateResp, nil
	}
	return &Store{ID: id}, nil
}

func TestServiceUpdateRejectsInvalidStorefrontThemeJSON(t *testing.T) {
	repo := &fakeStoreRepo{}
	svc := NewService(repo, nil)

	_, err := svc.Update(context.Background(), "store-1", UpdateInput{
		StorefrontTheme: json.RawMessage(`{not-json}`),
	})
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	ae, ok := apperrors.As(err)
	if !ok {
		t.Fatalf("expected app error, got %T", err)
	}
	if ae.Code != "invalid_storefront_theme" {
		t.Fatalf("expected invalid_storefront_theme, got %s", ae.Code)
	}
}

func TestServiceUpdateAppliesStorefrontThemePatch(t *testing.T) {
	repo := &fakeStoreRepo{}
	svc := NewService(repo, nil)
	theme := json.RawMessage(`{"layout":"bold-promo","preset":"warm"}`)

	_, err := svc.Update(context.Background(), "store-2", UpdateInput{
		StorefrontTheme: theme,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	raw, ok := repo.updatePatch["storefront_theme"]
	if !ok {
		t.Fatalf("expected storefront_theme patch key")
	}
	got, ok := raw.(json.RawMessage)
	if !ok {
		t.Fatalf("expected json.RawMessage, got %T", raw)
	}
	if string(got) != string(theme) {
		t.Fatalf("unexpected theme payload: got %s want %s", string(got), string(theme))
	}
}

// A slug ending in "admin" would be served the admin app (*admin.<base>), so
// no new store may take one; existing stores still resolve.
func TestNewSlugsMayNotEndInAdmin(t *testing.T) {
	svc := NewService(&fakeStoreRepo{}, nil)
	for _, slug := range []string{"sysadmin", "shop-admin", "admin"} {
		if ok, err := svc.IsSlugAvailable(context.Background(), slug); ok || err == nil {
			t.Errorf("IsSlugAvailable(%q) = %v, %v; want an error", slug, ok, err)
		} else if ae, _ := apperrors.As(err); ae == nil || ae.Code != "invalid_slug" {
			t.Errorf("IsSlugAvailable(%q) error = %v, want invalid_slug", slug, err)
		}
		if _, err := svc.Create(context.Background(), CreateInput{TenantID: "t", Slug: slug, Name: "n", CountryCode: "AU", CurrencyCode: "AUD"}); err == nil {
			t.Errorf("Create(%q) succeeded", slug)
		}
	}
	for _, slug := range []string{"admin-shop", "administer", "bondi-store"} {
		if ok, err := svc.IsSlugAvailable(context.Background(), slug); !ok || err != nil {
			t.Errorf("IsSlugAvailable(%q) = %v, %v; want available", slug, ok, err)
		}
	}
	if _, err := svc.GetBySlug(context.Background(), "sysadmin"); err != nil {
		t.Errorf("existing store lookup: %v", err)
	}
}

func TestCreateEnforcesPlanStoreLimit(t *testing.T) {
	in := CreateInput{TenantID: "t1", Slug: "second-shop", Name: "Second", CountryCode: "AU", CurrencyCode: "AUD", Timezone: "Australia/Sydney"}
	limit := func(n int) StoreLimitFunc {
		return func(context.Context, string) (int, error) { return n, nil }
	}

	repo := &fakeStoreRepo{existing: []Store{{Status: StatusActive}}}
	_, err := NewService(repo, nil).WithStoreLimit(limit(1)).Create(context.Background(), in)
	ae, ok := apperrors.As(err)
	if !ok || ae.Code != "store_limit_reached" {
		t.Fatalf("one store on a one-store plan: got %v", err)
	}

	// Archived stores don't count, and a negative limit means no cap.
	repo = &fakeStoreRepo{existing: []Store{{Status: StatusArchived}}}
	if _, err := NewService(repo, nil).WithStoreLimit(limit(1)).Create(context.Background(), in); err != nil {
		t.Fatalf("archived store counted: %v", err)
	}
	repo = &fakeStoreRepo{existing: []Store{{Status: StatusActive}, {Status: StatusActive}}}
	if _, err := NewService(repo, nil).WithStoreLimit(limit(-1)).Create(context.Background(), in); err != nil {
		t.Fatalf("unlimited plan refused: %v", err)
	}
}
