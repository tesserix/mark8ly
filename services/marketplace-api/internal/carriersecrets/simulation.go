package carriersecrets

import (
	"context"
	"errors"
	"strings"
)

type simulationStore struct {
	Store
	refs map[string]string
}

// NewSimulationReader accepts only references from a validated dev catalog.
// These values are fixture selectors, not credentials; they grant no API access.
func NewSimulationReader(fallback Store, refs map[string]string) Store {
	return &simulationStore{Store: fallback, refs: refs}
}
func (s *simulationStore) Get(ctx context.Context, ref string) (string, error) {
	if !strings.HasPrefix(ref, "simulation://") {
		return s.Store.Get(ctx, ref)
	}
	key, ok := s.refs[ref]
	if !ok {
		return "", errors.New("carriersecrets: simulation reference is not configured")
	}
	return key, nil
}
func (s *simulationStore) Destroy(ctx context.Context, ref string) error {
	if strings.HasPrefix(ref, "simulation://") {
		return errors.New("carriersecrets: platform simulations are read-only")
	}
	return s.Store.Destroy(ctx, ref)
}
