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
	"time"
)

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"http_status,omitempty"`
	Field   string `json:"field,omitempty"`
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
	Configure  bool   `json:"configure"`
	Manage     bool   `json:"manage"`
	ExpiresAt  string `json:"expires_at,omitempty"`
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

// Run writes readable results by default; --json selects machine output.
func Run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, dir string) int {
	args, machine := outputArguments(args)
	result, err := run(ctx, args, in, dir, errOut)
	if err != nil {
		e := &failure{Code: "local_error", Message: "local operation failed", exit: 1}
		var known *failure
		if errors.As(err, &known) {
			e = known
		}
		if writeErr := writeFailure(errOut, e, machine, args); writeErr != nil {
			return 1
		}
		return e.exit
	}
	if stream, ok := result.(streamResult); ok {
		if err := stream.write(ctx, out, machine); err != nil {
			var detail *failure
			if errors.As(err, &detail) {
				if writeErr := writeFailure(errOut, detail, machine, args); writeErr != nil {
					return 1
				}
				return detail.exit
			}
			return 6
		}
		return 0
	}
	if err := writeOutput(out, result, machine, args); err != nil {
		return 1
	}
	return 0
}

func run(ctx context.Context, args []string, in io.Reader, dir string, prompt io.Writer) (any, error) {
	if result, handled, err := discovery(ctx, args, dir); handled {
		return result, err
	}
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
			return map[string]any{"user_id": who.UserID, "tenant_id": who.TenantID, "stores": available, "auth_stage": "browser-session-grant", "access": map[string]bool{"configure": who.Configure, "manage": who.Manage}, "expires_at": who.ExpiresAt}, nil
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
	case "onboard check":
		var file, images string
		f.StringVar(&file, "file", "", "")
		f.StringVar(&images, "images", "", "")
		if err := parse(f, args[2:]); err != nil {
			return nil, err
		}
		return onboardCheck(file, images, prompt)
	case "auth logout":
		all := f.Bool("all", false, "")
		if err := parse(f, args[2:]); err != nil {
			return nil, err
		}
		if err := privateDir(dir, false); err != nil {
			return nil, err
		}
		if active, err := load(dir); err == nil && !*all {
			if err := forget(dir, active.Store.ID); err != nil {
				return nil, err
			}
		}
		if *all {
			if err := forgetAll(dir); err != nil {
				return nil, err
			}
		}
		err := os.Remove(filepath.Join(dir, "session.json"))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		return map[string]any{"logged_out": true, "remote_revoked": false, "all": *all}, nil
	case "auth status", "stores list", "stores use", "api get", "api request", "api upload", "api download", "api stream", "api import", "onboard apply":
		var selector, admin, path *string
		var method, file, productID, alt, kind, output, mapping, multipartManifest, imagesDir string
		var dryRun bool
		duration := 10 * time.Second
		if args[0] == "api" && (args[1] == "get" || args[1] == "request" || args[1] == "download") {
			f.StringVar(&output, "output", "", "")
		}
		if args[0] == "api" && args[1] == "stream" {
			f.DurationVar(&duration, "duration", 10*time.Second, "")
		}
		if args[0] == "api" && args[1] == "import" {
			f.StringVar(&file, "file", "", "")
			f.StringVar(&mapping, "mapping", "", "")
		}
		if args[0] == "onboard" {
			f.StringVar(&file, "file", "", "")
			f.StringVar(&imagesDir, "images", "", "")
			f.BoolVar(&dryRun, "dry-run", false, "")
		}
		var position int
		if args[0] == "api" && args[1] == "upload" {
			f.StringVar(&file, "file", "", "")
			f.StringVar(&productID, "product", "", "")
			f.StringVar(&alt, "alt", "", "")
			f.StringVar(&kind, "kind", "", "")
			f.IntVar(&position, "position", 0, "")
		}
		if args[0] == "stores" && args[1] == "use" {
			selector = f.String("store", "", "")
			admin = f.String("admin-url", "", "")
		}
		if args[0] == "api" && args[1] == "request" {
			f.StringVar(&method, "method", "", "")
			f.StringVar(&multipartManifest, "multipart", "", "")
			f.StringVar(&file, "file", "", "")
		}
		if args[0] == "api" {
			path = f.String("path", "", "")
		}
		if err := parse(f, args[2:]); err != nil {
			return nil, err
		}
		if selector != nil {
			if cached, ok, err := switchTo(dir, *selector, time.Now().UTC()); err != nil {
				return nil, err
			} else if ok {
				return public(cached), nil
			}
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
			return map[string]any{"tenant_id": who.TenantID, "stores": available, "sessions": sessionSummaries(dir, s.Store.ID, time.Now().UTC())}, nil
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
		s.Identity = who
		basePath := "/api/cli/stores/" + url.PathEscape(s.Store.ID) + "/"
		if args[0] == "onboard" {
			return onboardApply(ctx, c, s, file, imagesDir, dryRun, prompt)
		}
		if args[0] == "api" && args[1] == "import" {
			data, err := c.importCSV(ctx, basePath+"csv-imports", file, mapping)
			if err != nil {
				return nil, err
			}
			return map[string]any{"store_id": s.Store.ID, "response": safeJSON(data)}, nil
		}
		if args[0] == "api" && args[1] == "upload" {
			var data json.RawMessage
			var err error
			if kind != "" {
				if productID != "" {
					return nil, fail("usage", "choose --product or --kind, not both", 2)
				}
				data, err = uploadBrandingImage(ctx, c, s, kind, file)
			} else {
				data, err = uploadImage(ctx, c, s, productID, file, alt, position)
			}
			if err != nil {
				return nil, err
			}
			return map[string]any{"tenant_id": s.Identity.TenantID, "store_id": s.Store.ID, "response": data}, nil
		}
		if path != nil {
			if method == "" {
				method = "GET"
			}
			if strings.HasSuffix(*path, "/upload-url") {
				return nil, fail("usage", "use upload IMAGE --product ID; signed URLs are not printed", 2)
			}
			relative, err := operationPath(method, *path)
			if err != nil {
				return nil, err
			}
			op, _ := findOperation(method, strings.Split(relative, "?")[0])
			transport := op.Transport
			if args[1] == "download" {
				return c.download(ctx, basePath+relative, output)
			}
			if args[1] == "stream" {
				if transport != "stream" || duration <= 0 || duration > 15*time.Second {
					return nil, fail("usage", "stream requires an SSE path and --duration between 1ns and 15s", 2)
				}
				return streamResult{c, basePath + relative, duration}, nil
			}
			if transport == "download" || transport == "stream" || transport == "websocket" {
				return nil, fail("usage", "use download PATH --output FILE, or stream PATH for the setup-progress feed", 2)
			}

			if transport == "multipart" {
				if multipartManifest == "" || file != "" || output != "" {
					return nil, fail("usage", "use request POST PATH --multipart MANIFEST (or import-products for CSV)", 2)
				}
				data, err := c.multipartRequest(ctx, basePath+relative, multipartManifest, in, op)
				if err != nil {
					return nil, err
				}
				return map[string]any{"store_id": s.Store.ID, "response": safeJSON(data)}, nil
			}
			if multipartManifest != "" {
				return nil, fail("usage", "--multipart requires a multipart operation; use schema", 2)
			}
			var body []byte
			if method != "GET" {
				if file == "" && (method == "DELETE" || op.Input == "") {
					body = []byte("{}")
				} else {
					body, err = jsonBodyFor(file, in, op.Path == "products/:id/copy")
				}
				if err != nil {
					return nil, err
				}
			} else if file != "" {
				return nil, fail("usage", "GET does not accept a body", 2)
			}
			data, err := c.request(ctx, method, "/api/cli/stores/"+url.PathEscape(s.Store.ID)+"/"+relative, body)
			if err != nil {
				return nil, err
			}
			if output != "" {
				f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err != nil {
					return nil, fail("output_error", "choose a new private --output filename", 2)
				}
				_, writeErr := f.Write(data)
				closeErr := f.Close()
				if writeErr != nil || closeErr != nil {
					_ = os.Remove(output)
					return nil, fail("output_error", "cannot save response", 1)
				}
				return map[string]any{"store_id": s.Store.ID, "file": output, "bytes": len(data)}, nil
			}
			return map[string]any{"tenant_id": who.TenantID, "store_id": s.Store.ID, "response": safeJSON(data)}, nil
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
	return map[string]any{"api_url": s.APIURL, "admin_url": s.AdminURL, "user_id": s.Identity.UserID, "tenant_id": s.Identity.TenantID, "store": s.Store, "auth_method": s.Identity.AuthMethod, "auth_stage": "browser-session-grant", "access": map[string]bool{"configure": s.Identity.Configure, "manage": s.Identity.Manage}, "expires_at": s.Identity.ExpiresAt}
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
