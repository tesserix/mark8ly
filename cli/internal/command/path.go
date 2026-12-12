package command

import (
	"net/url"
	"strings"
)

func readPath(raw string) (string, error) {
	invalid := func() (string, error) {
		return "", fail("invalid_path", "provide a store-relative JSON read path without traversal, fragments or identity overrides", 2)
	}
	u, err := url.Parse(raw)
	if err != nil || raw == "" || u.IsAbs() || u.Host != "" || u.Fragment != "" || strings.HasPrefix(raw, "/") {
		return invalid()
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.ContainsAny(segment, "\\%:?#") {
			return invalid()
		}
	}
	if strings.Contains(u.EscapedPath(), "%") {
		return invalid()
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return invalid()
	}
	for key := range query {
		switch strings.ToLower(key) {
		case "tenant_id", "store_id", "user_id", "uid":
			return invalid()
		}
	}
	first := strings.Split(u.Path, "/")[0]
	switch first {
	case "products", "categories", "orders", "customers", "reviews", "coupons", "gift-cards", "loyalty", "campaigns", "segments", "branding", "audit-logs", "tickets", "team", "notifications", "notification-preferences", "dashboard":
		return u.String(), nil
	}
	return invalid()
}
