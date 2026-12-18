package carriersecrets

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

type stripeScope struct{}
type sandboxSlot struct{ tenant, store, field string }

func ForStripe(ctx context.Context, provider, tenant, store, mode, field string) context.Context {
	if provider != "stripe" || mode != "test" {
		return ctx
	}
	return context.WithValue(ctx, stripeScope{}, sandboxSlot{tenant, store, field})
}

func SandboxParameter(tenant, store, generation, field string) (string, error) {
	for _, id := range []string{tenant, store, generation} {
		u, err := uuid.Parse(id)
		if err != nil || u == uuid.Nil || u.String() != id {
			return "", errors.New("invalid Stripe scope")
		}
	}
	if field != "api_key" && field != "webhook_secret" {
		return "", errors.New("invalid Stripe field")
	}
	return stationPrefix + tenant + "/payment/" + store + "/stripe/test/" + generation + "/" + field, nil
}
func sandboxPath(name string) bool {
	p := strings.Split(strings.TrimPrefix(name, stationPrefix), "/")
	if len(p) != 7 {
		return false
	}
	want, err := SandboxParameter(p[0], p[2], p[5], p[6])
	return err == nil && name == want
}

type SandboxWriter func(context.Context, string, string, string, string, string) error
type sandboxStore struct {
	tenantParameterStore
	write SandboxWriter
}

func NewStripeSandboxReader(fallback Store, api RoleAssumer, write SandboxWriter) Store {
	return &sandboxStore{tenantParameterStore{fallback, api, "arn:aws:iam::737498657979:role/mark8ly-development-stripe-test-reader", "ap-south-1", "737498657979", "development"}, write}
}
func (s *sandboxStore) Get(ctx context.Context, ref string) (string, error) {
	if !strings.HasPrefix(ref, "ssm://"+stationPrefix) || !strings.Contains(ref, "/stripe/") {
		return s.Store.Get(ctx, ref)
	}
	slot, ok := ctx.Value(stripeScope{}).(sandboxSlot)
	name := strings.TrimPrefix(ref, "ssm://")
	if !ok || !sandboxPath(name) {
		return "", errors.New("invalid Stripe credential scope")
	}
	expected, err := SandboxParameter(slot.tenant, slot.store, strings.Split(strings.TrimPrefix(name, stationPrefix), "/")[5], slot.field)
	if err != nil || expected != name {
		return "", errors.New("Stripe credential scope mismatch")
	}
	return s.readParameter(ctx, ref)
}
func (s *sandboxStore) Put(ctx context.Context, scope Scope, value string) (string, error) {
	if scope.Domain != "payment" || scope.Provider != "stripe" {
		return s.Store.Put(ctx, scope, value)
	}
	slot, ok := ctx.Value(stripeScope{}).(sandboxSlot)
	if !ok || slot.tenant != scope.TenantID || slot.field != scope.Field || s.write == nil {
		return "", errors.New("invalid Stripe sandbox write scope")
	}
	generation := uuid.NewString()
	name, err := SandboxParameter(slot.tenant, slot.store, generation, scope.Field)
	if err != nil {
		return "", err
	}
	if err = s.write(ctx, slot.tenant, slot.store, generation, scope.Field, value); err != nil {
		return "", err
	}
	return "ssm://" + name, nil
}
