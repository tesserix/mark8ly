// log-guard checks complete Go log calls rather than individual diff lines.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func literal(e ast.Expr) string {
	if s, ok := e.(*ast.BasicLit); ok && s.Kind == token.STRING {
		v, _ := strconv.Unquote(s.Value)
		return v
	}
	return ""
}

func privateKey(key string) bool {
	key = strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(key))
	for _, part := range []string{"email", "phone", "password", "secret", "token", "cookie", "authorization", "credential", "address", "passport", "birth", "taxid", "nationalid", "aadhaar", "ssn", "cvv", "cardnumber", "textbody", "htmlbody", "payload"} {
		if strings.Contains(key, part) {
			return true
		}
	}
	switch key {
	case "to", "from", "name", "fullname", "firstname", "lastname", "recipient", "subject", "body", "data", "headers", "request", "response", "otp", "pin", "dob", "claims":
		return true
	}
	return false
}

func main() {
	root := "services"
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	fs := token.NewFileSet()
	violations := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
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
		f, err := parser.ParseFile(fs, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			msg := 0
			switch sel.Sel.Name {
			case "Info", "Warn", "Error", "Debug":
			case "InfoContext", "WarnContext", "ErrorContext", "DebugContext":
				msg = 1
			default:
				return true
			}
			if len(call.Args) <= msg {
				return true
			}
			report := func(reason string) { fmt.Printf("%s: %s\n", fs.Position(call.Pos()), reason); violations++ }
			if _, dynamic := call.Args[msg].(*ast.CallExpr); dynamic {
				report("log messages must not interpolate data")
			}
			var inspectAttrs func([]ast.Expr)
			inspectAttrs = func(args []ast.Expr) {
				for i := 0; i < len(args); i++ {
					arg := args[i]
					key := literal(arg)
					if attr, ok := arg.(*ast.CallExpr); ok && len(attr.Args) > 0 {
						key = literal(attr.Args[0])
						if sel, ok := attr.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Group" {
							inspectAttrs(attr.Args[1:])
						}
					}
					if privateKey(key) {
						report("personal or secret log attribute: " + key)
					}
					if literal(arg) != "" && i+1 < len(args) {
						i++
					}
				}
			}
			inspectAttrs(call.Args[msg+1:])
			return true
		})
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if violations > 0 {
		fmt.Printf("FAIL: %d unsafe logging patterns\n", violations)
		os.Exit(1)
	}
	fmt.Println("PASS: Go log calls omit personal payload fields and formatted messages")
}
