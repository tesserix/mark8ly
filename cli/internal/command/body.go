package command

import (
	"encoding/json"
	"io"
	"os"
	"strings"
)

func jsonBody(file string, in io.Reader) ([]byte, error) { return jsonBodyFor(file, in, false) }

func jsonBodyFor(file string, in io.Reader, copy bool) ([]byte, error) {
	if file == "" {
		return nil, fail("usage", "writes require --file FILE or --file - for stdin", 2)
	}
	reader := in
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return nil, fail("invalid_body", "cannot read JSON body file", 2)
		}
		defer func() { _ = f.Close() }()
		reader = f
	}
	raw, err := io.ReadAll(io.LimitReader(reader, 1024*1024+1))
	var body map[string]json.RawMessage
	if err != nil || len(raw) > 1024*1024 || json.Unmarshal(raw, &body) != nil || body == nil {
		return nil, fail("invalid_body", "provide a JSON object no larger than 1 MiB", 2)
	}
	for name := range body {
		if identityKey.MatchString(name) && (!copy || !strings.EqualFold(name, "target_store_id")) {
			return nil, fail("invalid_body", "identity fields are server-owned", 2)
		}
	}
	return raw, nil
}

func knownInputField(name string) bool {
	if name == "body" {
		return true
	}
	var schemas map[string]struct {
		Fields []struct {
			Name string `json:"name"`
		} `json:"fields"`
	}
	if json.Unmarshal(inputSchemaJSON, &schemas) != nil {
		return false
	}
	for _, schema := range schemas {
		for _, field := range schema.Fields {
			if name == field.Name {
				return true
			}
		}
	}
	return false
}
