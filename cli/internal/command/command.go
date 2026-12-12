// Package command implements the Mark8ly CLI's bootstrap authentication commands.
package command

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"http_status,omitempty"`
	exit    int
}

func (e *failure) Error() string { return e.Message }
func fail(code, message string, exit int) error {
	return &failure{Code: code, Message: message, exit: exit}
}

type identity struct {
	UserID     string `json:"user_id"`
	TenantID   string `json:"tenant_id"`
	AuthMethod string `json:"auth_method"`
}
type store struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Status string `json:"status"`
}
type session struct {
	APIURL   string   `json:"api_url"`
	AdminURL string   `json:"admin_url,omitempty"`
	Identity identity `json:"identity"`
	Store    store    `json:"store"`
	Token    string   `json:"token"`
}

// Run writes JSON results to stdout and safe JSON errors to stderr.
func Run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, dir string) int {
	result, err := run(ctx, args, in, dir, errOut)
	if err != nil {
		e := &failure{Code: "local_error", Message: "local operation failed", exit: 1}
		var known *failure
		if errors.As(err, &known) {
			e = known
		}
		_ = json.NewEncoder(errOut).Encode(map[string]any{"error": e})
		return e.exit
	}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return 1
	}
	return 0
}

func run(ctx context.Context, args []string, in io.Reader, dir string, prompt io.Writer) (any, error) {
	var err error
	args, err = shortArguments(args)
	if err != nil {
		return nil, err
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		return help(), nil
	}
	if len(args) < 2 {
		return nil, fail("usage", "expected a command and subcommand; run mark8ly help", 2)
	}
	f := flag.NewFlagSet(args[0]+" "+args[1], flag.ContinueOnError)
	f.SetOutput(io.Discard)
	switch args[0] + " " + args[1] {
	case "auth login", "auth discover":
		tokenStdin := f.Bool("token-stdin", false, "")
		api := f.String("api-url", "", "")
		var selector, admin, loginOrigin string
		var noBrowser bool
		if args[1] == "login" {
			f.StringVar(&selector, "store", "", "")
			f.StringVar(&admin, "admin-url", "", "")
			f.StringVar(&loginOrigin, "login-origin", "", "")
			f.BoolVar(&noBrowser, "no-browser", false, "")
		}
		if err := parse(f, args[2:]); err != nil {
			return nil, err
		}
		if admin != "" {
			target, err := targetFromAdminURL(admin)
			if err != nil {
				return nil, err
			}
			admin = target.origin
			if selector == "" {
				selector = target.slug
			}
			if *api == "" {
				if target.api == "" {
					return nil, fail("api_origin_required", "this admin site requires an explicit --api-url for its environment", 2)
				}
				*api = target.api
			}
		}
		if *api == "" {
			*api = "https://admin.mark8ly.com"
		}
		if args[1] == "login" && selector == "" && admin == "" {
			return nil, fail("usage", "use mark8ly login ADMIN_URL, or provide an explicit --store", 2)
		}
		base, err := origin(*api)
		if err != nil {
			return nil, err
		}
		var token string
		if !*tokenStdin && args[1] == "login" {
			if admin == "" {
				return nil, fail("usage", "browser login requires --admin-url or login ADMIN_URL", 2)
			}
			explicitLoginOrigin := loginOrigin != ""
			loginOrigin, err = browserOrigin(admin, base, loginOrigin)
			if err != nil {
				return nil, err
			}
			if !explicitLoginOrigin {
				if err := checkBrowserSupport(ctx, loginOrigin, base); err != nil {
					return nil, err
				}
			}
			launch := func(raw string) error {
				if noBrowser {
					return nil
				}
				return openBrowser(ctx, raw)
			}
			token, err = browserLogin(ctx, admin, loginOrigin, prompt, launch)
		} else {
			token, err = credential(in, *tokenStdin)
		}
		if err != nil {
			return nil, err
		}
		c := newClient(base, token)
		who, err := c.identity(ctx)
		if err != nil {
			return nil, err
		}
		available, err := c.stores(ctx)
		if err != nil {
			return nil, err
		}
		if args[1] == "discover" {
			return map[string]any{"user_id": who.UserID, "tenant_id": who.TenantID, "stores": available, "auth_stage": "browser-session-grant"}, nil
		}
		if selector == "" && admin != "" {
			resolved, err := c.resolveAdminStore(ctx, admin)
			if err != nil {
				return nil, err
			}
			selector = resolved
		}
		chosen, err := choose(available, selector)
		if err != nil {
			return nil, err
		}
		adminURL, err := c.adminURL(ctx, admin, chosen)
		if err != nil {
			return nil, err
		}
		s := session{APIURL: base, AdminURL: adminURL, Identity: who, Store: chosen, Token: token}
		if err := save(dir, s); err != nil {
			return nil, err
		}
		return public(s), nil
	case "auth logout":
		if err := parse(f, args[2:]); err != nil {
			return nil, err
		}
		if err := privateDir(dir, false); err != nil {
			return nil, err
		}
		err := os.Remove(filepath.Join(dir, "session.json"))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		return map[string]any{"logged_out": true, "remote_revoked": false}, nil
	case "auth status", "stores list", "stores use", "api get":
		var selector, admin, path *string
		if args[0] == "stores" && args[1] == "use" {
			selector = f.String("store", "", "")
			admin = f.String("admin-url", "", "")
		}
		if args[0] == "api" {
			path = f.String("path", "", "")
		}
		if err := parse(f, args[2:]); err != nil {
			return nil, err
		}
		s, err := load(dir)
		if err != nil {
			return nil, err
		}
		c := newClient(s.APIURL, s.Token)
		who, err := c.identity(ctx)
		if err != nil {
			return nil, err
		}
		if who.UserID != s.Identity.UserID || who.TenantID != s.Identity.TenantID {
			return nil, fail("context_changed", "verified identity changed; sign in again for the intended tenant", 4)
		}
		available, err := c.stores(ctx)
		if err != nil {
			return nil, err
		}
		if args[0] == "stores" && args[1] == "list" {
			return map[string]any{"tenant_id": who.TenantID, "stores": available}, nil
		}
		if selector != nil {
			chosen, err := choose(available, *selector)
			if err != nil {
				return nil, err
			}
			adminURL, err := c.adminURL(ctx, *admin, chosen)
			if err != nil {
				return nil, err
			}
			s.Store = chosen
			s.AdminURL = adminURL
			if err := save(dir, s); err != nil {
				return nil, err
			}
			return public(s), nil
		}
		chosen, err := choose(available, s.Store.ID)
		if err != nil {
			return nil, fail("store_unavailable", "active store is no longer available; run mark8ly stores and mark8ly use STORE", 5)
		}
		s.Store = chosen
		if path != nil {
			relative, err := readPath(*path)
			if err != nil {
				return nil, err
			}
			data, err := c.get(ctx, "/api/cli/stores/"+url.PathEscape(s.Store.ID)+"/"+relative)
			if err != nil {
				return nil, err
			}
			return map[string]any{"tenant_id": who.TenantID, "store_id": s.Store.ID, "response": json.RawMessage(data)}, nil
		}
		return public(s), nil
	default:
		return nil, fail("usage", "unknown command; run mark8ly help", 2)
	}
}

func parse(f *flag.FlagSet, args []string) error {
	if err := f.Parse(args); err != nil || f.NArg() != 0 {
		return fail("usage", "invalid flags or extra arguments; run mark8ly help", 2)
	}
	return nil
}
func public(s session) any {
	return map[string]any{"api_url": s.APIURL, "admin_url": s.AdminURL, "user_id": s.Identity.UserID, "tenant_id": s.Identity.TenantID, "store": s.Store, "auth_method": s.Identity.AuthMethod, "auth_stage": "browser-session-grant"}
}
func choose(stores []store, selector string) (store, error) {
	var matches []store
	for _, s := range stores {
		if selector != "" && (s.ID == selector || s.Slug == selector) {
			matches = append(matches, s)
		}
	}
	if len(matches) != 1 {
		return store{}, fail("store_not_found", "select one available store by exact slug or ID using stores list", 5)
	}
	s := matches[0]
	if s.ID == "" || s.Slug == "" || strings.ContainsAny(s.ID, "/\\?#%") {
		return store{}, fail("invalid_response", "server returned invalid store metadata", 1)
	}
	return s, nil
}
