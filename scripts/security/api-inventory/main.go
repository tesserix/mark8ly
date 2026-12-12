// api-inventory lists declared HTTP route registrations for review, without claiming effective auth.
package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type route struct {
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Function string   `json:"function,omitempty"`
	Method   string   `json:"method"`
	Path     string   `json:"path_literal"`
	Receiver string   `json:"receiver,omitempty"`
	Handlers []string `json:"declared_handlers,omitempty"`
}

func main() {
	fs := token.NewFileSet()
	routes := []route{}
	err := filepath.WalkDir("services", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "third_party" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(fs, path, src, 0)
		if err != nil {
			return err
		}
		text := func(n ast.Node) string {
			return strings.Join(strings.Fields(string(src[fs.Position(n.Pos()).Offset:fs.Position(n.End()).Offset])), " ")
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch sel.Sel.Name {
				case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "Any":
				default:
					return true
				}
				lit, ok := call.Args[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				value, _ := strconv.Unquote(lit.Value)
				if !strings.HasPrefix(value, "/") {
					return true
				}
				r := route{File: path, Line: fs.Position(call.Pos()).Line, Function: fn.Name.Name, Method: sel.Sel.Name, Path: value, Receiver: text(sel.X)}
				for _, h := range call.Args[1:] {
					r.Handlers = append(r.Handlers, text(h))
				}
				routes = append(routes, r)
				return true
			})
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	err = filepath.WalkDir("apps", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", ".next":
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Base(path) != "route.ts" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(path), "/app/")
		if len(parts) != 2 {
			return nil
		}
		routePath := "/" + strings.TrimSuffix(parts[1], "/route.ts")
		if routePath == "/route.ts" {
			routePath = "/"
		}
		found := false
		for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
			for i, line := range strings.Split(string(src), "\n") {
				if strings.Contains(line, "export") && (strings.Contains(line, "function "+method+"(") || strings.Contains(line, "const "+method+" ")) {
					routes = append(routes, route{File: path, Line: i + 1, Method: method, Path: routePath})
					found = true
				}
			}
		}
		if !found {
			routes = append(routes, route{File: path, Line: 1, Method: "inspect exports", Path: routePath})
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].File == routes[j].File {
			return routes[i].Line < routes[j].Line
		}
		return routes[i].File < routes[j].File
	})
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(routes); err != nil {
		panic(err)
	}
}
