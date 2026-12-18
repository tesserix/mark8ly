package carriersecrets

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

const stationPrefix = "/mark8ly/development/tenants/"

func StationParameter(tenant, store, generation string) (string, error) {
	for _, id := range []string{tenant, store, generation} {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || parsed.String() != id {
			return "", errors.New("invalid ShipStation credential scope")
		}
	}
	return stationPrefix + tenant + "/shipping/" + store + "/shipstation/" + generation + "/api-key", nil
}
func stationPath(name string) bool {
	parts := strings.Split(strings.TrimPrefix(name, stationPrefix), "/")
	if len(parts) != 6 {
		return false
	}
	expected, err := StationParameter(parts[0], parts[2], parts[4])
	return err == nil && expected == name
}
func StationReferenceMatches(ref, tenant, store string) bool {
	return strings.HasPrefix(ref, "ssm://"+stationPrefix+tenant+"/shipping/"+store+"/shipstation/") && stationPath(strings.TrimPrefix(ref, "ssm://"))
}

type stationScope struct{}

func ForShippingAccount(ctx context.Context, provider, tenant, store string) context.Context {
	if provider != "shipengine" {
		return ctx
	}
	return context.WithValue(ctx, stationScope{}, [2]string{tenant, store})
}

func NewStationReader(fallback Store, api RoleAssumer) Store {
	return &stationReader{tenantParameterStore{fallback, api, "arn:aws:iam::737498657979:role/mark8ly-development-shipstation-reader", "ap-south-1", "737498657979", "development"}}
}

type stationReader struct{ tenantParameterStore }

func (s *stationReader) Get(ctx context.Context, ref string) (string, error) {
	if !strings.HasPrefix(ref, "ssm://"+stationPrefix) || !strings.Contains(ref, "/shipstation/") {
		return s.Store.Get(ctx, ref)
	}
	scope, ok := ctx.Value(stationScope{}).([2]string)
	if !ok || !StationReferenceMatches(ref, scope[0], scope[1]) {
		return "", errors.New("ShipStation credential ownership mismatch")
	}
	return s.readParameter(ctx, ref)
}
func (s *stationReader) Put(ctx context.Context, scope Scope, value string) (string, error) {
	if scope.Domain == "shipping" && scope.Provider == "shipengine" {
		return "", errors.New("ShipStation writes require the provisioner")
	}
	return s.Store.Put(ctx, scope, value)
}
