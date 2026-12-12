package command

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

var platformAdminHost = regexp.MustCompile(`^([a-z0-9](?:[a-z0-9-]*[a-z0-9])?)-admin(-uat)?\.(dev\.mark8ly\.com|mark8ly\.(?:com|dev))$`)

type adminTarget struct{ origin, slug, api string }

func targetFromAdminURL(raw string) (adminTarget, error) {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	normalized, err := origin(raw)
	if err != nil {
		return adminTarget{}, err
	}
	u, err := url.Parse(normalized)
	if err != nil {
		return adminTarget{}, err
	}
	u.Host = strings.ToLower(u.Host)
	if u.Scheme != "https" || u.Port() != "" {
		return adminTarget{}, fail("invalid_admin_url", "provide an HTTPS admin site without a port", 2)
	}
	target := adminTarget{origin: u.String()}
	if match := platformAdminHost.FindStringSubmatch(u.Hostname()); match != nil {
		target.slug = match[1]
		if match[2] == "" {
			target.api = "https://admin." + match[3]
		}
		return target, nil
	}
	if strings.HasPrefix(u.Hostname(), "admin.") && len(strings.Split(u.Hostname(), ".")) >= 3 && !strings.HasSuffix(u.Hostname(), ".mark8ly.com") && !strings.HasSuffix(u.Hostname(), ".mark8ly.dev") {
		return target, nil
	}
	return adminTarget{}, fail("invalid_admin_url", "use your store's admin URL, such as https://wear-your-art-admin.mark8ly.com", 2)
}

func shortArguments(args []string) ([]string, error) {
	if len(args) == 0 {
		return args, nil
	}
	switch args[0] {
	case "login":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return nil, fail("usage", "use mark8ly login ADMIN_URL [--token-stdin]", 2)
		}
		for _, arg := range args[2:] {
			if arg == "--admin-url" || strings.HasPrefix(arg, "--admin-url=") {
				return nil, fail("usage", "provide the admin URL once, immediately after login", 2)
			}
		}
		return append([]string{"auth", "login", "--admin-url", args[1]}, args[2:]...), nil
	case "status", "logout", "discover":
		return append([]string{"auth", args[0]}, args[1:]...), nil
	case "stores":
		if len(args) == 1 {
			return []string{"stores", "list"}, nil
		}
	case "use":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return nil, fail("usage", "use mark8ly use STORE_SLUG_OR_ID", 2)
		}
		return append([]string{"stores", "use", "--store", args[1]}, args[2:]...), nil
	case "download", "stream":
		if len(args) < 2 {
			return nil, fail("usage", "use mark8ly "+args[0]+" PATH", 2)
		}
		return append([]string{"api", args[0], "--path", args[1]}, args[2:]...), nil
	case "import-products":
		if len(args) < 2 {
			return nil, fail("usage", "use mark8ly import-products FILE [--mapping FILE]", 2)
		}
		return append([]string{"api", "import", "--file", args[1]}, args[2:]...), nil
	case "upload":
		if len(args) < 2 {
			return nil, fail("usage", "use mark8ly upload IMAGE --product ID [--alt TEXT] [--position N]", 2)
		}
		return append([]string{"api", "upload", "--file", args[1]}, args[2:]...), nil
	case "request":
		if len(args) < 3 {
			return nil, fail("usage", "use mark8ly request METHOD PATH --file FILE_OR_DASH", 2)
		}
		return append([]string{"api", "request", "--method", args[1], "--path", args[2]}, args[3:]...), nil
	case "get":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return nil, fail("usage", "use mark8ly get 'products?limit=20'", 2)
		}
		return append([]string{"api", "get", "--path", args[1]}, args[2:]...), nil
	}
	return args, nil
}

func (c *client) resolveAdminStore(ctx context.Context, admin string) (string, error) {
	u, err := url.Parse(admin)
	if err != nil {
		return "", err
	}
	raw, err := c.get(ctx, "/api/cli/resolve-domain?domain="+url.QueryEscape(strings.TrimPrefix(u.Hostname(), "admin.")))
	if err != nil {
		return "", err
	}
	var result struct {
		StoreID string `json:"store_id"`
		Slug    string `json:"slug"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.StoreID == "" || result.Slug == "" {
		return "", fail("admin_mismatch", "admin site does not resolve to an available store", 4)
	}
	return result.StoreID, nil
}
