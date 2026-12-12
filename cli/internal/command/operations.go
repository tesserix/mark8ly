package command

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

//go:embed operations.json
var operationJSON []byte

type operation struct {
	Scope       string          `json:"scope,omitempty"`
	Transport   string          `json:"transport,omitempty"`
	Source      string          `json:"source,omitempty"`
	Input       string          `json:"input,omitempty"`
	Query       string          `json:"query,omitempty"`
	Method      string          `json:"method"`
	Path        string          `json:"path"`
	Description string          `json:"description"`
	Example     json.RawMessage `json:"example,omitempty"`
}

func operations() []operation {
	var result []operation
	if err := json.Unmarshal(operationJSON, &result); err != nil {
		return nil
	}
	return result
}

var pathSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var identityKey = regexp.MustCompile(`(?i)tenant|store.?id|user.?id|^uid$|internal.?auth|acting`)

func operationPath(method, raw string) (string, error) {
	invalid := func() (string, error) {
		return "", fail("invalid_path", "use schema to choose a supported store-relative path without traversal or identity overrides", 2)
	}
	u, err := url.Parse(raw)
	if err != nil || raw == "" || u.IsAbs() || u.Host != "" || u.Fragment != "" || strings.Contains(u.EscapedPath(), "%") {
		return invalid()
	}
	parts := strings.Split(u.Path, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\%:?#") {
			return invalid()
		}
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return invalid()
	}
	for name := range query {
		if identityKey.MatchString(name) {
			return invalid()
		}
	}
	if method != "GET" && u.RawQuery != "" {
		return invalid()
	}
	if _, ok := findOperation(method, u.Path); ok {
		return u.String(), nil
	}
	return invalid()
}

func findOperation(method, path string) (operation, bool) {
	parts := strings.Split(path, "/")
	for _, op := range operations() {
		pattern := strings.Split(op.Path, "/")
		if method != op.Method || len(pattern) != len(parts) {
			continue
		}
		matches := true
		for i, p := range pattern {
			if (strings.HasPrefix(p, ":") && !pathSegment.MatchString(parts[i])) || (!strings.HasPrefix(p, ":") && p != parts[i]) {
				matches = false
				break
			}
		}
		if matches {
			return op, true
		}
	}
	return operation{}, false
}
