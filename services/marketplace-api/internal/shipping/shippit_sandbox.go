package shipping

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
)

// ShippitSandboxCatalog permits only explicitly configured tenant pickup credentials.
type ShippitSandboxCatalog struct {
	parameters []string
	allowed    map[string]bool
}

// ShippitSandboxParameter is the development-only, single-location credential slot.
func ShippitSandboxParameter(tenantID, storeID, warehouseID string) string {
	return "/mark8ly/development/tenants/" + tenantID + "/shipping/" + storeID + "/" + warehouseID + "/shippit/test/api-key"
}

func NewShippitSandboxCatalog(raw string) (*ShippitSandboxCatalog, error) {
	c := &ShippitSandboxCatalog{allowed: map[string]bool{}}
	if raw == "" {
		return c, nil
	}
	if json.Unmarshal([]byte(raw), &c.parameters) != nil || len(c.parameters) > 100 {
		return nil, errors.New("shippit: invalid sandbox credential configuration")
	}
	for _, name := range c.parameters {
		parts := strings.Split(name, "/")
		if len(parts) != 11 || parts[1] != "mark8ly" || parts[2] != "development" || parts[3] != "tenants" ||
			parts[5] != "shipping" || parts[8] != "shippit" || parts[9] != "test" || parts[10] != "api-key" {
			return nil, errors.New("shippit: invalid tenant sandbox parameter")
		}
		for _, index := range []int{4, 6, 7} {
			id, err := uuid.Parse(parts[index])
			if err != nil || id == uuid.Nil || id.String() != parts[index] {
				return nil, errors.New("shippit: invalid sandbox scope")
			}
		}
		if name != ShippitSandboxParameter(parts[4], parts[6], parts[7]) || c.allowed[name] {
			return nil, errors.New("shippit: duplicate or invalid sandbox parameter")
		}
		c.allowed[name] = true
	}
	return c, nil
}

func (c *ShippitSandboxCatalog) Parameters() []string {
	if c == nil {
		return nil
	}
	return append([]string(nil), c.parameters...)
}

func (c *ShippitSandboxCatalog) Reference(tenantID, storeID, warehouseID string) string {
	if c == nil {
		return ""
	}
	name := ShippitSandboxParameter(tenantID, storeID, warehouseID)
	if !c.allowed[name] {
		return ""
	}
	return "ssm://" + name
}
