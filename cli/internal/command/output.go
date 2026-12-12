package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

func outputArguments(args []string) ([]string, bool) {
	values := map[string]bool{"--multipart": true, "--file": true, "--output": true, "--mapping": true, "--product": true, "--alt": true, "--position": true, "--kind": true, "--api-url": true, "--admin-url": true, "--store": true, "--login-origin": true, "--duration": true, "--path": true}
	clean := make([]string, 0, len(args))
	machine := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			clean = append(clean, args[i:]...)
			break
		}
		if arg == "--json" || arg == "--json=true" {
			machine = true
			continue
		}
		if arg == "--json=false" {
			machine = false
			continue
		}
		if arg == "-h" {
			arg = "--help"
		}
		clean = append(clean, arg)
		if values[arg] && i+1 < len(args) {
			i++
			clean = append(clean, args[i])
		}
	}
	return clean, machine
}

func consoleText(s string) string {
	var parts []string
	for _, r := range s {
		if (unicode.IsControl(r) && r != '\n') || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			parts = append(parts, fmt.Sprintf("\\u%04x", r))
		} else {
			parts = append(parts, string(r))
		}
	}
	return strings.Join(parts, "")
}

func scalar(v any) string {
	switch x := v.(type) {
	case nil:
		return "(not set)"
	case bool:
		if x {
			return "yes"
		}
		return "no"
	case string:
		return consoleText(x)
	default:
		return fmt.Sprint(x)
	}
}

func label(s string) string {
	words := strings.Fields(strings.ReplaceAll(s, "_", " "))
	for i, w := range words {
		switch strings.ToLower(w) {
		case "id", "api", "url", "sku", "seo", "csv", "uid", "utc":
			words[i] = strings.ToUpper(w)
		default:
			r := []rune(w)
			if len(r) > 0 {
				r[0] = unicode.ToUpper(r[0])
				words[i] = string(r)
			}
		}
	}
	return consoleText(strings.Join(words, " "))
}

func textTable(rows [][]string) string {
	if len(rows) == 0 {
		return "No results.\n"
	}
	widths := make([]int, len(rows[0]))
	normalized := make([][]string, len(rows))
	for i, row := range rows {
		normalized[i] = make([]string, len(widths))
		for j := range widths {
			if j < len(row) {
				normalized[i][j] = strings.ReplaceAll(consoleText(row[j]), "\n", " ")
			}
			if n := utf8.RuneCountInString(normalized[i][j]); n > widths[j] {
				widths[j] = n
			}
		}
	}
	lines := make([]string, len(rows))
	for i, row := range normalized {
		cells := make([]string, len(row))
		for j, v := range row {
			cells[j] = v
			if j < len(row)-1 {
				cells[j] += strings.Repeat(" ", widths[j]-utf8.RuneCountInString(v)+2)
			}
		}
		lines[i] = strings.TrimRight(strings.Join(cells, ""), " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

func keys(m map[string]any) []string {
	result := make([]string, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	sort.Strings(result)
	return result
}

func readable(v any, indent string) string {
	switch value := v.(type) {
	case map[string]any:
		if len(value) == 0 {
			return indent + "No results.\n"
		}
		var lines []string
		for _, k := range keys(value) {
			switch child := value[k].(type) {
			case map[string]any, []any:
				lines = append(lines, indent+label(k)+":\n"+readable(child, indent+"  "))
			default:
				lines = append(lines, indent+label(k)+": "+strings.ReplaceAll(scalar(child), "\n", "\n"+indent+"  ")+"\n")
			}
		}
		return strings.Join(lines, "")
	case []any:
		if len(value) == 0 {
			return indent + "No results.\n"
		}
		columns := []string{}
		if first, ok := value[0].(map[string]any); ok {
			preferred := []string{"id", "title", "name", "slug", "handle", "status", "sku", "price", "inventory_quantity", "provider", "mode", "method", "path"}
			for _, k := range append(preferred, keys(first)...) {
				if len(columns) >= 8 {
					break
				}
				if _, ok := first[k]; !ok {
					continue
				}
				switch first[k].(type) {
				case map[string]any, []any:
					continue
				}
				duplicate := false
				for _, c := range columns {
					if c == k {
						duplicate = true
					}
				}
				if !duplicate {
					columns = append(columns, k)
				}
			}
		}
		if len(columns) > 0 && indent == "" {
			rows := [][]string{make([]string, len(columns))}
			for i, k := range columns {
				rows[0][i] = strings.ToUpper(label(k))
			}
			for _, entry := range value {
				m, ok := entry.(map[string]any)
				if !ok {
					columns = nil
					break
				}
				row := make([]string, len(columns))
				for i, k := range columns {
					row[i] = scalar(m[k])
				}
				rows = append(rows, row)
			}
			if len(columns) > 0 {
				return textTable(rows)
			}
		}
		var lines []string
		for i, entry := range value {
			switch entry.(type) {
			case map[string]any, []any:
				lines = append(lines, fmt.Sprintf("%s%d.\n", indent, i+1)+readable(entry, indent+"  "))
			default:
				lines = append(lines, indent+"- "+scalar(entry)+"\n")
			}
		}
		return strings.Join(lines, "")
	default:
		return indent + scalar(v) + "\n"
	}
}

func commandName(args []string) string {
	if len(args) == 0 {
		return "help"
	}
	switch args[0] {
	case "--version", "-v":
		return "version"
	case "--help", "-h":
		return "help"
	case "auth", "api":
		if len(args) > 1 {
			return args[1]
		}
	}
	return args[0]
}

func readableHelp(m map[string]any) string {
	if usage, ok := m["usage"].(string); ok {
		text := "USAGE\n  " + usage + "\n\nOPTIONS\n"
		rows := [][]string{{"OPTION", "TYPE", "DESCRIPTION"}}
		if flags, ok := m["flags"].([]any); ok {
			for _, flag := range flags {
				f := flag.(map[string]any)
				rows = append(rows, []string{scalar(f["name"]), scalar(f["type"]), scalar(f["description"])})
			}
		}
		rows = append(rows, []string{"--json", "boolean", "Use JSON output for scripts"})
		text += textTable(rows)
		if examples, ok := m["examples"].([]any); ok && len(examples) > 0 {
			text += "\nEXAMPLES\n"
			for _, e := range examples {
				text += "  " + scalar(e) + "\n"
			}
		}
		return text + "\nRun 'mark8ly schema RESOURCE' to discover API parameters.\n"
	}
	descriptions := map[string]string{"login": "Connect to a store using browser sign-in", "status": "Show active store and permissions", "stores": "List authorized store context", "use": "Select a store explicitly", "get": "Read store data", "request": "Call a store admin API", "download": "Save an export or private file", "stream": "Watch setup progress", "import-products": "Submit a product CSV import", "schema": "Discover operations and parameters", "version": "Show CLI and server versions", "upload": "Upload product or branding images", "logout": "Remove local credentials", "help": "Show help"}
	rows := [][]string{}
	if commands, ok := m["commands"].([]any); ok {
		for _, entry := range commands {
			name := strings.Fields(scalar(entry))[0]
			rows = append(rows, []string{name, descriptions[name]})
		}
	}
	return "Mark8ly CLI — manage your connected store\n\nUSAGE\n  mark8ly <command> [options]\n\nCOMMANDS\n" + textTable(rows) + "\nGLOBAL OPTIONS\n  --help, -h       Show help\n  --version, -v    Show version\n  --json           Use JSON output for scripts\n\nEXAMPLES\n  mark8ly login https://new-demo-store-admin.dev.mark8ly.com\n  mark8ly status\n  mark8ly schema products\n  mark8ly help upload\n\nAll store operations use the currently connected store.\n"
}

func readableSchema(m map[string]any) string {
	rows := [][]string{{"METHOD", "PATH", "PERMISSION", "BODY", "QUERY"}}
	if operations, ok := m["operations"].([]any); ok {
		for _, entry := range operations {
			o := entry.(map[string]any)
			scope := o["scope"]
			if scope == nil {
				scope = "read"
				if o["method"] != "GET" {
					scope = "configure"
				}
			}
			rows = append(rows, []string{scalar(o["method"]), scalar(o["path"]), scalar(scope), scalar(o["input"]), scalar(o["query"])})
		}
	}
	text := "OPERATIONS\n" + textTable(rows)
	if types, ok := m["types"].(map[string]any); ok {
		for _, name := range keys(types) {
			definition := types[name].(map[string]any)
			fields, _ := definition["fields"].([]any)
			rows = [][]string{{"PARAMETER", "TYPE", "REQUIRED", "VALIDATION"}}
			for _, entry := range fields {
				f := entry.(map[string]any)
				rows = append(rows, []string{scalar(f["name"]), scalar(f["type"]), scalar(f["required"]), scalar(f["validation"])})
			}
			text += "\n" + name + "\n" + textTable(rows)
		}
	}
	return text + "\nReplace path placeholders with IDs returned by get.\nPass JSON request bodies with --file FILE or --file - for stdin.\n"
}

func writeOutput(out io.Writer, result any, machine bool, args []string) error {
	if machine {
		return json.NewEncoder(out).Encode(result)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	m, _ := value.(map[string]any)
	name := commandName(args)
	text := ""
	switch {
	case m["commands"] != nil || m["usage"] != nil:
		text = readableHelp(m)
	case name == "version":
		if m["client_version"] != nil {
			text = fmt.Sprintf("CLI: %s\nServer: %s\nProtocol: %s\nCompatible: %s\nRevision: %s\n", scalar(m["client_version"]), scalar(m["version"]), scalar(m["protocol"]), scalar(m["compatible"]), scalar(m["revision"]))
		} else {
			text = fmt.Sprintf("mark8ly/%s %s %s/%s (revision %s)\n", scalar(m["version"]), scalar(m["go_version"]), scalar(m["os"]), scalar(m["arch"]), scalar(m["revision"]))
		}
	case name == "schema":
		text = readableSchema(m)
	case m["event"] == "progress":
		if data, ok := m["data"].(map[string]any); ok && data["percent"] != nil {
			text = fmt.Sprintf("Setup progress: %s%% (%s/%s steps)\n", scalar(data["percent"]), scalar(data["completed_steps"]), scalar(data["total_steps"]))
		} else {
			text = readable(value, "")
		}
	case name == "logout":
		text = "Signed out.\n"
	default:
		if body, ok := m["response"]; ok {
			value = body
			m, _ = body.(map[string]any)
		}
		if data, ok := m["data"].([]any); ok {
			text = readable(data, "")
			if meta, ok := m["meta"]; ok {
				text += "\n" + readable(meta, "")
			}
		} else {
			text = readable(value, "")
		}
	}
	_, err = io.WriteString(out, text)
	return err
}

func writeFailure(out io.Writer, e *failure, machine bool, args []string) error {
	if machine {
		return json.NewEncoder(out).Encode(map[string]any{"error": e})
	}
	text := "mark8ly: error: " + consoleText(e.Message)
	if e.Field != "" {
		text += " (parameter: " + consoleText(e.Field) + ")"
	}
	if e.Status != 0 {
		text += fmt.Sprintf(" (HTTP %d)", e.Status)
	}
	text += "\n"
	if e.exit == 2 {
		if len(args) > 0 {
			known := map[string]bool{"help": true, "login": true, "status": true, "stores": true, "use": true, "get": true, "request": true, "download": true, "stream": true, "import-products": true, "schema": true, "version": true, "upload": true, "logout": true, "auth": true, "api": true, "--help": true, "--version": true, "-v": true}
			if !known[args[0]] && len(args[0]) <= 32 {
				best := ""
				score := 3
				for k := range known {
					if strings.HasPrefix(k, "-") {
						continue
					}
					if d := editDistance(args[0], k); d < score || (d == score && k < best) {
						best = k
						score = d
					}
				}
				if best != "" && score <= 2 {
					text += "\nDid you mean '" + best + "'?\n"
				}
			}
		}
		text += "\nUsage: mark8ly <command> [options]\nRun 'mark8ly help' or 'mark8ly help <command>' for details.\n"
	}
	_, err := io.WriteString(out, text)
	return err
}

func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		next := make([]int, len(b)+1)
		next[0] = i + 1
		for j := range len(b) {
			cost := 0
			if a[i] != b[j] {
				cost = 1
			}
			next[j+1] = min(next[j]+1, row[j+1]+1, row[j]+cost)
		}
		row = next
	}
	return row[len(b)]
}

// StartupError renders a configuration lookup failure in the requested format.
func StartupError(args []string, out io.Writer) int {
	args, machine := outputArguments(args)
	if err := writeFailure(out, &failure{Code: "credential_storage", Message: "cannot locate user configuration directory", exit: 1}, machine, args); err != nil {
		return 1
	}
	return 1
}
