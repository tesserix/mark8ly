package carriersecrets

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

func (t CredentialTarget) StationParameter(tenant, store, generation string) (string, error) {
	if t.Account() == "" {
		return "", errors.New("invalid credential stage")
	}
	for _, id := range []string{tenant, store, generation} {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || parsed.String() != id {
			return "", errors.New("invalid ShipStation credential scope")
		}
	}
	return t.prefix() + tenant + "/shipping/" + store + "/shipstation/" + generation + "/api-key", nil
}
func (t CredentialTarget) stationPath(name string) bool {
	parts := strings.Split(strings.TrimPrefix(name, t.prefix()), "/")
	if len(parts) != 6 {
		return false
	}
	expected, err := t.StationParameter(parts[0], parts[2], parts[4])
	return err == nil && expected == name
}
func StationReferenceMatches(ref, tenant, store string) bool {
	for _, t := range []CredentialTarget{Development, Production} {
		if strings.HasPrefix(ref, "ssm://"+t.prefix()+tenant+"/shipping/"+store+"/shipstation/") && t.stationPath(strings.TrimPrefix(ref, "ssm://")) {
			return true
		}
	}
	return false
}

func (t CredentialTarget) EasyshipParameter(tenant, store, generation string) (string, error) {
	path, err := t.StationParameter(tenant, store, generation)
	return strings.Replace(path, "/shipstation/", "/easyship/", 1), err
}
func (t CredentialTarget) easyshipPath(name string) bool {
	parts := strings.Split(strings.TrimPrefix(name, t.prefix()), "/")
	if len(parts) != 6 {
		return false
	}
	path, err := t.EasyshipParameter(parts[0], parts[2], parts[4])
	return err == nil && name == path
}
func EasyshipReferenceMatches(ref, tenant, store string) bool {
	for _, t := range []CredentialTarget{Development, Production} {
		if strings.HasPrefix(ref, "ssm://"+t.prefix()+tenant+"/shipping/"+store+"/easyship/") && t.easyshipPath(strings.TrimPrefix(ref, "ssm://")) {
			return true
		}
	}
	return false
}

type easyScope struct{}
type stationScope struct{}

func ForShippingAccount(ctx context.Context, provider, tenant, store string) context.Context {
	if provider == "easyship" {
		return context.WithValue(ctx, easyScope{}, [2]string{tenant, store})
	}
	if provider != "shipengine" {
		return ctx
	}
	return context.WithValue(ctx, stationScope{}, [2]string{tenant, store})
}

func NewStationReader(fallback Store, api RoleAssumer, t CredentialTarget) Store {
	return &stationReader{tenantParameterStore{fallback, api, t.Role("shipstation", "reader"), "ap-south-1", t.Account(), string(t)}}
}

type stationReader struct{ tenantParameterStore }

func (s *stationReader) Get(ctx context.Context, ref string) (string, error) {
	scopeEasy, isEasy := ctx.Value(easyScope{}).([2]string)
	if isEasy || strings.Contains(ref, "/easyship/") {
		t := CredentialTarget(s.stage)
		if !isEasy || !EasyshipReferenceMatches(ref, scopeEasy[0], scopeEasy[1]) || !t.easyshipPath(strings.TrimPrefix(ref, "ssm://")) {
			return "", errors.New("Easyship credential ownership mismatch")
		}
		reader := s.tenantParameterStore
		reader.role = t.Role("easyship", "reader")
		return reader.readParameter(ctx, ref)
	}
	if !strings.HasPrefix(ref, "ssm://") || !strings.Contains(ref, "/shipstation/") {
		return s.Store.Get(ctx, ref)
	}
	scope, ok := ctx.Value(stationScope{}).([2]string)
	if !ok || !StationReferenceMatches(ref, scope[0], scope[1]) {
		return "", errors.New("ShipStation credential ownership mismatch")
	}
	return s.readParameter(ctx, ref)
}
func (s *stationReader) Put(ctx context.Context, scope Scope, value string) (string, error) {
	if scope.Domain == "shipping" && (scope.Provider == "shipengine" || scope.Provider == "easyship") {
		return "", errors.New("ShipStation writes require the provisioner")
	}
	return s.Store.Put(ctx, scope, value)
}
