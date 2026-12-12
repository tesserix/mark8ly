// Command routes inventories the owning store API and its JSON request bodies.
package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

type field struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Required   bool   `json:"required"`
	Validation string `json:"validation"`
}
type body struct {
	Input       string  `json:"input,omitempty"`
	Fields      []field `json:"fields,omitempty"`
	Query       string  `json:"query,omitempty"`
	QueryFields []field `json:"query_fields,omitempty"`
	FormFields  []field `json:"form_fields,omitempty"`
}
type route struct {
	Method  string `json:"method"`
	Path    string `json:"path"`
	Handler string `json:"handler"`
	Source  string `json:"source"`
	body
}

func main() {
	const file = "services/marketplace-api/internal/handlers/admin/routes.go"
	fs := token.NewFileSet()
	tree, err := parser.ParseFile(fs, file, nil, 0)
	if err != nil {
		panic(err)
	}
	type declaration struct {
		fn     *ast.FuncDecl
		source []byte
		path   string
	}
	declarations := map[string]declaration{}
	methods := map[string]body{}
	queries := map[string]body{}
	helperCalls := map[string][]string{}
	forms := map[string][]field{}
	files, err := filepath.Glob("services/marketplace-api/internal/handlers/admin/*.go")
	if err != nil {
		panic(err)
	}
	files = append(files, "services/marketplace-api/internal/billing/appaddon/handler.go")
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		f, err := parser.ParseFile(fs, path, src, 0)
		if err != nil {
			panic(err)
		}
		snippet := func(e ast.Node) string {
			return strings.TrimSpace(string(src[fs.Position(e.Pos()).Offset:fs.Position(e.End()).Offset]))
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if fn.Recv == nil {
				declarations[fn.Name.Name] = declaration{fn, src, path}
			}
			key := fn.Name.Name
			receiverName, receiverType := "", ""
			if fn.Recv != nil {
				recv := fn.Recv.List[0].Type
				if star, ok := recv.(*ast.StarExpr); ok {
					recv = star.X
				}
				id, ok := recv.(*ast.Ident)
				if !ok {
					continue
				}
				receiverType = id.Name
				if len(fn.Recv.List[0].Names) > 0 {
					receiverName = fn.Recv.List[0].Names[0].Name
				}
				key = receiverType + "." + fn.Name.Name
				if f.Name.Name != "admin" {
					key = f.Name.Name + "." + key
				}
			}
			vars := map[string]ast.Expr{}
			var directQueries []field
			seenQueries := map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if spec, ok := n.(*ast.ValueSpec); ok && spec.Type != nil {
					for _, name := range spec.Names {
						vars[name.Name] = spec.Type
					}
				}
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				for _, arg := range call.Args {
					if id, ok := arg.(*ast.Ident); !ok || id.Name != "c" {
						continue
					}
					switch target := call.Fun.(type) {
					case *ast.Ident:
						helperCalls[key] = append(helperCalls[key], target.Name)
					case *ast.SelectorExpr:
						if recv, ok := target.X.(*ast.Ident); ok && recv.Name == receiverName && receiverName != "" {
							helperCalls[key] = append(helperCalls[key], receiverType+"."+target.Sel.Name)
						}
					}
					break
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if sel.Sel.Name == "FormFile" || sel.Sel.Name == "PostForm" || sel.Sel.Name == "FormValue" {
					if literal, ok := call.Args[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
						name, err := strconv.Unquote(literal.Value)
						if err == nil {
							typ := "string"
							if sel.Sel.Name == "FormFile" {
								typ = "file"
							}
							forms[key] = append(forms[key], field{name, typ, false, "validated by handler/domain"})
						}
					}
				}
				queryType := ""
				switch sel.Sel.Name {
				case "Query", "DefaultQuery", "GetQuery":
					queryType = "string"
				case "QueryArray", "GetQueryArray":
					queryType = "[]string"
				case "QueryMap", "GetQueryMap":
					queryType = "map[string]string"
				}
				if queryType != "" {
					if receiver, ok := sel.X.(*ast.Ident); ok && receiver.Name == "c" {
						if literal, ok := call.Args[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
							name, err := strconv.Unquote(literal.Value)
							if err == nil && !seenQueries[name] {
								directQueries = append(directQueries, field{name, queryType, false, "validated by handler/domain"})
								seenQueries[name] = true
							}
						}
					}
					return true
				}
				if sel.Sel.Name != "ShouldBindJSON" && sel.Sel.Name != "BindJSON" && sel.Sel.Name != "ShouldBindQuery" {
					return true
				}
				arg := call.Args[0]
				if unary, ok := arg.(*ast.UnaryExpr); ok {
					arg = unary.X
				}
				variable, ok := arg.(*ast.Ident)
				if !ok {
					return true
				}
				typ := vars[variable.Name]
				if typ == nil {
					return true
				}
				inputType := snippet(typ)
				if f.Name.Name != "admin" {
					inputType = f.Name.Name + "." + inputType
				}
				result := body{Input: inputType}
				if st, ok := typ.(*ast.StructType); ok {
					result.Input = key + "Input"
					for _, f := range st.Fields.List {
						if f.Tag == nil {
							continue
						}
						tag, err := strconv.Unquote(f.Tag.Value)
						if err != nil {
							continue
						}
						tags := reflect.StructTag(tag)
						name := strings.Split(tags.Get("json"), ",")[0]
						if name == "" {
							name = strings.Split(tags.Get("form"), ",")[0]
						}
						if name == "" || name == "-" {
							continue
						}
						rule := tags.Get("binding")
						result.Fields = append(result.Fields, field{name, snippet(f.Type), strings.Contains(","+rule+",", ",required,"), rule})
					}
				}
				if sel.Sel.Name == "ShouldBindQuery" {
					if len(result.Fields) > 0 {
						result.Input = key + "Query"
					}
					queries[key] = result
				} else {
					methods[key] = result
				}
				return true
			})
			if len(directQueries) > 0 {
				q := queries[key]
				if q.Input == "" {
					q.Input = key + "Query"
				}
				q.Fields = append(q.Fields, directQueries...)
				queries[key] = q
			}
		}
	}
	// Shared parsers own filters too; carry their wire fields to each routed caller.
	for pass := 0; pass < len(helperCalls); pass++ {
		changed := false
		for caller, callees := range helperCalls {
			for _, callee := range callees {
				namesForm := map[string]bool{}
				for _, f := range forms[caller] {
					namesForm[f.Name] = true
				}
				for _, f := range forms[callee] {
					if !namesForm[f.Name] {
						forms[caller] = append(forms[caller], f)
						namesForm[f.Name] = true
						changed = true
					}
				}
				inherited := queries[callee]
				if inherited.Input == "" {
					continue
				}
				q := queries[caller]
				if q.Input == "" {
					q.Input = inherited.Input
					changed = true
				}
				names := map[string]bool{}
				for _, f := range q.Fields {
					names[f.Name] = true
				}
				for _, f := range inherited.Fields {
					if !names[f.Name] {
						q.Fields = append(q.Fields, f)
						names[f.Name] = true
						changed = true
					}
				}
				queries[caller] = q
			}
		}
		if !changed {
			break
		}
	}
	deps := map[string]string{}
	for _, decl := range tree.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok {
			for _, spec := range gen.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.Name == "Deps" {
					if st, ok := ts.Type.(*ast.StructType); ok {
						for _, f := range st.Fields.List {
							t := f.Type
							if star, ok := t.(*ast.StarExpr); ok {
								t = star.X
							}
							if id, ok := t.(*ast.Ident); ok {
								for _, name := range f.Names {
									deps[name.Name] = id.Name
								}
							}
						}
					}
				}
			}
		}
	}

	literal := func(e ast.Expr) string {
		if v, ok := e.(*ast.BasicLit); ok && v.Kind == token.STRING {
			s, _ := strconv.Unquote(v.Value)
			return s
		}
		return ""
	}
	var routes []route
	var collect func(string, string, map[string]bool)
	collect = func(name, base string, visiting map[string]bool) {
		decl, ok := declarations[name]
		if !ok || visiting[name] {
			return
		}
		visiting[name] = true
		defer delete(visiting, name)
		fn := decl.fn
		groups := map[string]string{}
		handlers := map[string]string{}
		if fn.Type.Params != nil {
			for index, parameter := range fn.Type.Params.List {
				typ := strings.TrimPrefix(string(decl.source[fs.Position(parameter.Type.Pos()).Offset:fs.Position(parameter.Type.End()).Offset]), "*")
				for _, identifier := range parameter.Names {
					if index == 0 {
						groups[identifier.Name] = base
					} else {
						handlers[identifier.Name] = typ
					}
				}
			}
		}
		var resolve func(ast.Expr) string
		resolve = func(e ast.Expr) string {
			if id, ok := e.(*ast.Ident); ok {
				return groups[id.Name]
			}
			if c, ok := e.(*ast.CallExpr); ok {
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Group" && len(c.Args) > 0 {
					return resolve(sel.X) + literal(c.Args[0])
				}
			}
			return ""
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && len(a.Rhs) == 1 {
				if id, ok := a.Lhs[0].(*ast.Ident); ok {
					if c, ok := a.Rhs[0].(*ast.CallExpr); ok {
						if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Group" {
							groups[id.Name] = resolve(c)
						}
					}
				}
			}
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); ok {
				if _, known := declarations[id.Name]; known && strings.HasPrefix(resolve(call.Args[0]), "/api/v1/admin/stores/:storeId") {
					collect(id.Name, resolve(call.Args[0]), visiting)
				}
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !strings.Contains("|GET|POST|PUT|PATCH|DELETE|", "|"+sel.Sel.Name+"|") {
				return true
			}
			full := resolve(sel.X) + literal(call.Args[0])
			const prefix = "/api/v1/admin/stores/:storeId/"
			if !strings.HasPrefix(full, prefix) {
				return true
			}
			handler := call.Args[len(call.Args)-1]
			text := string(decl.source[fs.Position(handler.Pos()).Offset:fs.Position(handler.End()).Offset])
			parts := strings.Split(text, ".")
			key := ""
			if len(parts) == 3 && parts[0] == "deps" {
				key = deps[parts[1]] + "." + parts[2]
			}
			if len(parts) == 2 {
				key = handlers[parts[0]] + "." + parts[1]
			}
			input := methods[key]
			q := queries[key]
			input.Query = q.Input
			input.QueryFields = q.Fields
			input.FormFields = forms[key]
			routes = append(routes, route{sel.Sel.Name, strings.TrimPrefix(full, prefix), text, decl.path + ":" + strconv.Itoa(fs.Position(call.Pos()).Line), input})
			return true
		})
	}
	collect("RegisterAdmin", "/api/v1", map[string]bool{})
	if err := json.NewEncoder(os.Stdout).Encode(routes); err != nil {
		panic(err)
	}
}
