package carriersecrets

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

type stripeScope struct{}
type stripeSlot struct{ tenant, store, mode, field string }

func ForStripe(ctx context.Context, provider, tenant, store, mode, field string) context.Context {
	if provider != "stripe" || (mode != "test" && mode != "live") {
		return ctx
	}
	return context.WithValue(ctx, stripeScope{}, stripeSlot{tenant, store, mode, field})
}

func (t CredentialTarget) StripeParameter(tenant, store, generation, field string) (string, error) {
	if t.Account() == "" {
		return "", errors.New("invalid credential stage")
	}
	for _, id := range []string{tenant, store, generation} {
		u, err := uuid.Parse(id)
		if err != nil || u == uuid.Nil || u.String() != id {
			return "", errors.New("invalid Stripe scope")
		}
	}
	if field != "api_key" && field != "webhook_secret" {
		return "", errors.New("invalid Stripe field")
	}
	return t.prefix() + tenant + "/payment/" + store + "/stripe/" + t.Mode() + "/" + generation + "/" + field, nil
}
func (t CredentialTarget) stripePath(name string) bool {
	p := strings.Split(strings.TrimPrefix(name, t.prefix()), "/")
	if len(p) != 7 {
		return false
	}
	want, err := t.StripeParameter(p[0], p[2], p[5], p[6])
	return err == nil && name == want
}

type StripeWriter func(context.Context, string, string, string, string, string) error
type stripeStore struct {
	tenantParameterStore
	write StripeWriter
}

func NewStripeReader(fallback Store, api RoleAssumer, t CredentialTarget, write StripeWriter) Store {
	return &stripeStore{tenantParameterStore{fallback, api, t.Role("stripe-"+t.Mode(), "reader"), "ap-south-1", t.Account(), string(t)}, write}
}
func (s *stripeStore) StripeTarget() CredentialTarget { return CredentialTarget(s.stage) }

func (s *stripeStore) Get(ctx context.Context, ref string) (string, error) {
	if !strings.HasPrefix(ref, "ssm://") || !strings.Contains(ref, "/stripe/") {
		return s.Store.Get(ctx, ref)
	}
	t := CredentialTarget(s.stage)
	slot, ok := ctx.Value(stripeScope{}).(stripeSlot)
	name := strings.TrimPrefix(ref, "ssm://")
	if !ok || slot.mode != t.Mode() || !t.stripePath(name) {
		return "", errors.New("invalid Stripe credential scope")
	}
	expected, err := t.StripeParameter(slot.tenant, slot.store, strings.Split(strings.TrimPrefix(name, t.prefix()), "/")[5], slot.field)
	if err != nil || expected != name {
		return "", errors.New("Stripe credential scope mismatch")
	}
	return s.readParameter(ctx, ref)
}
func (s *stripeStore) Put(ctx context.Context, scope Scope, value string) (string, error) {
	if scope.Domain != "payment" || scope.Provider != "stripe" {
		return s.Store.Put(ctx, scope, value)
	}
	t := CredentialTarget(s.stage)
	slot, ok := ctx.Value(stripeScope{}).(stripeSlot)
	if !ok || slot.mode != t.Mode() || slot.tenant != scope.TenantID || slot.field != scope.Field || s.write == nil {
		return "", errors.New("invalid Stripe write scope")
	}
	generation := uuid.NewString()
	name, err := t.StripeParameter(slot.tenant, slot.store, generation, scope.Field)
	if err != nil {
		return "", err
	}
	if err = s.write(ctx, slot.tenant, slot.store, generation, scope.Field, value); err != nil {
		return "", err
	}
	return "ssm://" + name, nil
}
