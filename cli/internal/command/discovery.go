package command

import (
	"context"
	_ "embed"
	"encoding/json"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
)

//go:embed protocol.json
var protocolJSON []byte

var revision = "unknown"
var buildVersion = ""

//go:embed input-schemas.json
var inputSchemaJSON []byte

func discovery(ctx context.Context, args []string, dir string) (any, bool, error) {
	if len(args) == 0 {
		return nil, false, nil
	}
	command := args[0]
	if command == "--version" || command == "-v" {
		command = "version"
	}
	if command == "version" {
		if len(args) > 1 {
			if len(args) != 2 || args[1] != "--server" {
				return nil, true, fail("usage", "use version [--server]", 2)
			}
			s, err := load(dir)
			if err != nil {
				return nil, true, err
			}
			raw, err := newClient(s.APIURL, s.Token).get(ctx, "/api/cli/version")
			if err != nil {
				return nil, true, err
			}
			var server map[string]any
			if json.Unmarshal(raw, &server) != nil {
				return nil, true, fail("invalid_response", "server returned invalid version metadata", 1)
			}
			var local map[string]any
			if json.Unmarshal(protocolJSON, &local) != nil {
				return nil, true, fail("local_error", "invalid CLI version metadata", 1)
			}
			if buildVersion != "" {
				local["version"] = buildVersion
			}
			server["client_version"] = local["version"]
			server["compatible"] = server["protocol"] == local["protocol"]
			return server, true, nil
		}
		var result map[string]any
		if err := json.Unmarshal(protocolJSON, &result); err != nil {
			return nil, true, err
		}
		if buildVersion != "" {
			result["version"] = buildVersion
		}
		result["os"] = runtime.GOOS
		result["arch"] = runtime.GOARCH
		result["go_version"] = runtime.Version()
		result["revision"] = revision
		result["operation_count"] = len(operations())
		result["modified"] = strings.HasSuffix(revision, "-dirty")
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				if s.Key == "vcs.revision" {
					result["revision"] = s.Value
				}
				if s.Key == "vcs.modified" {
					result["modified"] = s.Value == "true"
				}
			}
		}
		return result, true, nil
	}
	if command == "schema" {
		if len(args) > 2 {
			return nil, true, fail("usage", "use schema [PATH_OR_RESOURCE]", 2)
		}
		selected := operations()
		if len(args) == 2 {
			selected = nil
			for _, op := range operations() {
				candidate := strings.Split(args[1], "?")[0]
				actual := strings.Split(candidate, "/")
				pattern := strings.Split(op.Path, "/")
				matches := len(actual) == len(pattern)
				for i, p := range pattern {
					if matches && p != actual[i] && (!strings.HasPrefix(p, ":") || !pathSegment.MatchString(actual[i])) {
						matches = false
					}
				}
				if op.Path == candidate || strings.HasPrefix(op.Path, candidate+"/") || matches {
					selected = append(selected, op)
				}
			}
			if len(selected) == 0 {
				return nil, true, fail("unknown_resource", "no operation matches; use schema to list supported resources", 2)
			}
		}
		return map[string]any{"operations": selected, "types": selectedInputSchemas(selected), "body_input": "--file FILE or --file -; JSON object, at most 1 MiB", "path_parameters": "Replace :id, :provider, :variantId and :mediaId with the resource identifier; use get to find IDs.", "source": "Fields and validation rules are generated from backend wire DTOs. Backend permission, domain and plan checks remain authoritative."}, true, nil
	}
	if command == "help" && len(args) == 2 {
		return commandHelp(args[1]), true, nil
	}
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			return commandHelp(command), true, nil
		}
	}
	return nil, false, nil
}

func commandHelp(name string) any {
	usages := map[string]string{
		"download":        "mark8ly download PATH --output FILE",
		"stream":          "mark8ly stream dashboard/setup-progress/stream [--duration 10s]",
		"import-products": "mark8ly import-products FILE [--mapping FILE]",
		"login":           "mark8ly login ADMIN_URL [--no-browser] [--token-stdin] [--api-url ORIGIN] [--login-origin ORIGIN]",
		"get":             "mark8ly get 'RESOURCE?key=value' [--output FILE]",
		"request":         "mark8ly request GET|POST|PUT|PATCH|DELETE PATH [--file FILE|- | --multipart MANIFEST|-] [--output FILE]",
		"upload":          "mark8ly upload IMAGE (--product ID [--alt TEXT] [--position N] | --kind logo|favicon|hero)",
		"schema":          "mark8ly schema [PATH_OR_RESOURCE]",
		"version":         "mark8ly version [--server]",
		"status":          "mark8ly status", "stores": "mark8ly stores", "use": "mark8ly use STORE_SLUG_OR_ID", "logout": "mark8ly logout",
	}
	if usage, ok := usages[name]; ok {
		flags := map[string][]map[string]any{
			"download":        {{"name": "--output", "type": "path", "required": true, "description": "Create a private file without overwriting an existing file; limit 64 MiB"}},
			"stream":          {{"name": "--duration", "type": "duration", "default": "10s", "description": "Watch setup progress for at most 15 seconds; --json selects JSON lines"}},
			"import-products": {{"name": "--mapping", "type": "JSON filename", "description": "Optional source-column to canonical-field mapping; multipart total limit 4 MiB"}},
			"get":             {{"name": "--output", "type": "path", "description": "Save the full private response to a new 0600 file"}},
			"request":         {{"name": "--output", "type": "path", "description": "Save the full private response to a new 0600 file"}, {"name": "--multipart", "type": "path or -", "description": "Manifest with fields text values and files local paths for supported multipart endpoints; use stdin for sensitive metadata"}, {"name": "--file", "type": "path or -", "required": "POST, PUT, PATCH", "description": "Read a JSON object from a file or stdin. Use stdin for credential settings; body values are never command-line flags."}},
			"upload":          {{"name": "--product", "type": "string", "description": "ID of a product in the active store"}, {"name": "--kind", "type": "logo|favicon|hero", "description": "Upload and set a branding image instead of a product image"}, {"name": "--alt", "type": "string", "default": "", "description": "Accessible description for a product image"}, {"name": "--position", "type": "integer", "default": 0, "description": "Product image ordering, starting at zero"}},
			"login":           {{"name": "--no-browser", "type": "boolean", "default": false, "description": "Print the sign-in URL and wait on this machine"}, {"name": "--token-stdin", "type": "boolean", "default": false, "description": "Import an existing CLI grant from stdin"}, {"name": "--api-url", "type": "origin", "description": "Pin an API origin explicitly for development"}, {"name": "--login-origin", "type": "origin", "description": "Override browser origin for controlled local integration tests"}},
			"version":         {{"name": "--server", "type": "boolean", "default": false, "description": "Read version and source revision from the active store's API origin"}},
		}
		examples := map[string][]string{
			"request": {"mark8ly request PUT settings/delivery/mode --file delivery-mode.json", "mark8ly request POST products --file product.json"},
			"get":     {"mark8ly get 'products?page=1&page_size=20'", "mark8ly get settings/delivery"},
			"upload":  {"mark8ly upload backpack.jpg --product PRODUCT_ID --alt 'Canvas backpack'", "mark8ly upload logo.png --kind logo"},
			"schema":  {"mark8ly schema products", "mark8ly schema settings/payments"},
			"login":   {"mark8ly login https://new-demo-store-admin.dev.mark8ly.com"},
		}
		return map[string]any{"flags": flags[name], "examples": examples[name], "command": name, "usage": usage, "discovery": "mark8ly schema RESOURCE lists methods, path parameters, examples, input fields and backend validation rules", "output": "Readable text by default; --json selects JSON output for scripts. Errors and browser progress use stderr.", "writes": "require explicit configuration approval at browser login; no automatic retries; read state before retrying an unknown outcome"}
	}
	return help()
}

func selectedInputSchemas(selected []operation) any {
	var all map[string]json.RawMessage
	if json.Unmarshal(inputSchemaJSON, &all) != nil {
		return map[string]any{}
	}
	needed := map[string]json.RawMessage{}
	pending := []string{}
	for _, op := range selected {
		if op.Input != "" {
			pending = append(pending, op.Input)
		}
		if op.Query != "" {
			pending = append(pending, op.Query)
		}
	}
	ref := regexp.MustCompile(`[A-Z][A-Za-z0-9_]*`)
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if _, ok := needed[name]; ok {
			continue
		}
		raw, ok := all[name]
		if !ok {
			continue
		}
		needed[name] = raw
		var schema struct {
			Fields []struct {
				Type string `json:"type"`
			} `json:"fields"`
		}
		if json.Unmarshal(raw, &schema) == nil {
			for _, field := range schema.Fields {
				pending = append(pending, ref.FindAllString(field.Type, -1)...)
			}
		}
	}
	return needed
}
