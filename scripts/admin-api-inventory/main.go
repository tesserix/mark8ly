// Command admin-api-inventory records route declarations without starting services.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type route struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Function string `json:"function"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Chain    string `json:"declared_handlers"`
}

func main() {
	var routes []route
	roots := []string{"services/marketplace-api", "services/platform-api", "services/auth-bff", "services/otto"}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fs := token.NewFileSet()
			file, err := parser.ParseFile(fs, path, src, 0)
			if err != nil {
				return err
			}
			literal := func(e ast.Expr) string {
				if l, ok := e.(*ast.BasicLit); ok && l.Kind == token.STRING {
					s, _ := strconv.Unquote(l.Value)
					return s
				}
				return ""
			}
			snippet := func(e ast.Node) string {
				return strings.Join(strings.Fields(string(src[fs.Position(e.Pos()).Offset:fs.Position(e.End()).Offset])), " ")
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				groups := map[string]string{"router": "/api/v1", "r": "<mount>", "public": "/api/v1", "internal": "/internal", "storeRoute": "/api/v1/admin/stores/:storeId"}
				var resolve func(ast.Expr) string
				resolve = func(e ast.Expr) string {
					if id, ok := e.(*ast.Ident); ok {
						if p, ok := groups[id.Name]; ok {
							return p
						}
						return "<" + id.Name + ">"
					}
					if call, ok := e.(*ast.CallExpr); ok {
						if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Group" && len(call.Args) > 0 {
							return resolve(sel.X) + literal(call.Args[0])
						}
					}
					return "<mount>"
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && len(a.Rhs) == 1 {
						if id, ok := a.Lhs[0].(*ast.Ident); ok {
							if call, ok := a.Rhs[0].(*ast.CallExpr); ok {
								if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Group" {
									groups[id.Name] = resolve(call)
								}
							}
						}
					}
					call, ok := n.(*ast.CallExpr)
					if !ok || len(call.Args) == 0 {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					if !strings.Contains("|GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|Any|", "|"+sel.Sel.Name+"|") {
						return true
					}
					if l, ok := call.Args[0].(*ast.BasicLit); !ok || l.Kind != token.STRING {
						return true
					}
					var handlers []string
					for _, a := range call.Args[1:] {
						handlers = append(handlers, snippet(a))
					}
					routes = append(routes, route{path, fs.Position(call.Pos()).Line, fn.Name.Name, sel.Sel.Name, resolve(sel.X) + literal(call.Args[0]), strings.Join(handlers, ", ")})
					return true
				})
			}
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].File == routes[j].File {
			return routes[i].Line < routes[j].Line
		}
		return routes[i].File < routes[j].File
	})
	b, err := json.MarshalIndent(routes, "", "  ")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("docs/cli/api-inventory.json", append(b, '\n'), 0644); err != nil {
		panic(err)
	}
	var md strings.Builder
	md.WriteString("# API declaration inventory\n\nGenerated with `go run ./scripts/admin-api-inventory/main.go` from repository root.\n\nThis is a static declaration index, not proof of deployed availability, authentication, or payload compatibility. Conditional/nil-gated routes are included. `<mount>` and `<receiver>` denote caller-owned prefixes; inspect the linked registrar and its main wiring before use. Middleware inherited from groups and handler-internal checks are not expanded. Marketplace `router` assumes `/api/v1`; platform `public` and `internal` assume `/api/v1` and `/internal`. Auth-BFF `/auth` versus `/api/v1` mounts are caller-owned. Otto mounts are caller-owned. Source line references are snapshots. Test-only and non-literal/dynamically registered paths are excluded.\n\n")
	last := ""
	for _, r := range routes {
		if r.File != last {
			md.WriteString("\n## " + r.File + "\n\n| Method | Declared path | Handler / route checks | Source |\n|---|---|---|---|\n")
			last = r.File
		}
		fmt.Fprintf(&md, "| %s | `%s` | `%s` | [L%d](../../%s#L%d) |\n", r.Method, r.Path, strings.ReplaceAll(r.Chain, "|", "\\|"), r.Line, r.File, r.Line)
	}
	md.WriteString("\n## Admin UI pages\n\n")
	err = filepath.WalkDir("apps/admin/app", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && filepath.Base(path) == "page.tsx" {
			fmt.Fprintf(&md, "- [%s](../../%s)\n", strings.TrimPrefix(path, "apps/admin/app/"), path)
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	md.WriteString("\n## Admin Next.js API routes\n\nThese paths use browser-session authentication and are not interchangeable with the Go bearer endpoints.\n\n")
	err = filepath.WalkDir("apps/admin/app/api", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && filepath.Base(path) == "route.ts" {
			fmt.Fprintf(&md, "- [%s](../../%s)\n", strings.TrimPrefix(path, "apps/admin/app"), path)
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	md.WriteString("\n## Admin server actions and API clients\n\nNamed exported functions are indexed below; arrow exports and framework-generated action IDs are not parsed. These are source functions, not extra public REST endpoints. Review these adapters as well as route files when implementing a UI task.\n\n")
	exported := regexp.MustCompile(`export\s+(?:async\s+)?function\s+([A-Za-z0-9_]+)`)
	err = filepath.WalkDir("apps/admin", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".next") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".test.ts") {
			return nil
		}
		if !strings.Contains(filepath.Base(path), "actions") && !strings.HasPrefix(path, "apps/admin/lib/api/") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var names []string
		for _, match := range exported.FindAllSubmatch(data, -1) {
			names = append(names, string(match[1]))
		}
		fmt.Fprintf(&md, "- [%s](../../%s): %s\n", path, path, strings.Join(names, ", "))
		return nil
	})
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("docs/cli/api-inventory.md", []byte(md.String()), 0644); err != nil {
		panic(err)
	}
	fmt.Printf("Indexed %d route declarations\n", len(routes))
}
