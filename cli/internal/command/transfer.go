package command

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (c *client) download(ctx context.Context, path, file string) (any, error) {
	if file == "" {
		return nil, fail("usage", "downloads require --output FILE", 2)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+path, nil)
	if err != nil {
		return nil, fail("invalid_request", "cannot construct download", 2)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fail("network_error", "download failed", 6)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 200 {
		return nil, &failure{Code: "download_refused", Message: "download refused; verify permissions and server support", Status: res.StatusCode, exit: transferExit(res.StatusCode)}
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, fail("output_error", "cannot create private output file; choose a new filename", 2)
	}
	size, copyErr := io.Copy(f, io.LimitReader(res.Body, 64*1024*1024+1))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || size > 64*1024*1024 {
		_ = os.Remove(file)
		return nil, fail("download_failed", "download interrupted or exceeds 64 MiB; incomplete file removed", 6)
	}
	return map[string]any{"file": file, "bytes": size, "content_type": res.Header.Get("Content-Type")}, nil
}

func (c *client) importCSV(ctx context.Context, path, file, mappingFile string) (json.RawMessage, error) {
	if mappingFile == "-" {
		return nil, fail("usage", "--mapping requires a JSON filename", 2)
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fail("invalid_file", "cannot read CSV file", 2)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 4*1024*1024))
	if err != nil || len(data) > 4*1024*1024-64*1024 {
		return nil, fail("invalid_file", "CSV must be smaller than 4 MiB including multipart overhead", 2)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filepath.Base(file))
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(data); err != nil {
		return nil, err
	}
	if mappingFile != "" {
		mapping, err := jsonBody(mappingFile, nil)
		if err != nil {
			return nil, err
		}
		if len(mapping) > 32*1024 {
			return nil, fail("invalid_body", "column mapping exceeds 32 KiB", 2)
		}
		if err := writer.WriteField("column_mapping", string(mapping)); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	raw, err := c.requestContent(ctx, "POST", path, body.Bytes(), writer.FormDataContentType())
	return json.RawMessage(raw), err
}

type streamResult struct {
	client   *client
	path     string
	duration time.Duration
}

func (s streamResult) write(ctx context.Context, out io.Writer, machine bool) error {
	// Lambda gateways can buffer SSE; polling the same authorized snapshot also rechecks membership on every read.
	path := strings.TrimSuffix(s.path, "/stream")
	raw, err := s.client.get(ctx, path)
	if err != nil {
		return err
	}
	emit := func(data []byte) error {
		return writeOutput(out, map[string]any{"event": "progress", "data": json.RawMessage(data)}, machine, []string{"stream"})
	}
	if err := emit(raw); err != nil {
		return err
	}
	watch, cancel := context.WithTimeout(ctx, s.duration)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-watch.Done():
			return nil
		case <-ticker.C:
			next, err := s.client.get(watch, path)
			if err != nil {
				if watch.Err() != nil {
					return nil
				}
				return err
			}
			if !bytes.Equal(raw, next) {
				if err := emit(next); err != nil {
					return err
				}
				raw = next
			}
		}
	}
}

func safeJSON(raw []byte) json.RawMessage {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return json.RawMessage(`null`)
	}
	var clean func(any) any
	clean = func(v any) any {
		switch item := v.(type) {
		case map[string]any:
			for key, val := range item {
				lower := strings.ToLower(key)
				if strings.Contains(lower, "secret") || lower == "plaintext" || lower == "api_key" || lower == "token" || lower == "access_token" || lower == "refresh_token" || strings.Contains(lower, "upload_url") {
					item[key] = "[redacted; use --output FILE]"
				} else {
					item[key] = clean(val)
				}
			}
		case []any:
			for i, val := range item {
				item[i] = clean(val)
			}
		case string:
			if strings.Contains(item, "X-Amz-Signature=") || strings.Contains(item, "X-Goog-Signature=") {
				return "[redacted; use --output FILE]"
			}
		}
		return v
	}
	result, err := json.Marshal(clean(value))
	if err != nil {
		return json.RawMessage(`null`)
	}
	return json.RawMessage(result)
}

func transferExit(status int) int {
	switch status {
	case 401:
		return 3
	case 403:
		return 4
	case 402:
		return 8
	case 429:
		return 9
	default:
		return 5
	}
}

func (c *client) multipartRequest(ctx context.Context, path, manifest string, in io.Reader, op operation) (json.RawMessage, error) {
	raw, err := jsonBody(manifest, in)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Fields map[string]string `json:"fields"`
		Files  map[string]string `json:"files"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&payload) != nil || len(payload.Files) == 0 {
		return nil, fail("invalid_body", "multipart manifest requires fields and files objects", 2)
	}
	var schemas map[string]struct {
		Fields []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(inputSchemaJSON, &schemas); err != nil {
		return nil, err
	}
	allowed := map[string]string{}
	for _, f := range schemas[op.Input].Fields {
		allowed[f.Name] = f.Type
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, value := range payload.Fields {
		if allowed[name] != "string" {
			return nil, fail("invalid_body", "unknown multipart text field; use schema for supported parameters", 2)
		}
		if err := writer.WriteField(name, value); err != nil {
			return nil, err
		}
	}
	for name, file := range payload.Files {
		if allowed[name] != "file" {
			return nil, fail("invalid_body", "unknown multipart file field; use schema for supported parameters", 2)
		}
		f, err := os.Open(file)
		if err != nil {
			return nil, fail("invalid_file", "cannot read multipart file", 2)
		}
		data, readErr := io.ReadAll(io.LimitReader(f, 4*1024*1024+1))
		closeErr := f.Close()
		if readErr != nil || closeErr != nil || len(data) > 4*1024*1024 {
			return nil, fail("invalid_file", "multipart file cannot be read or exceeds 4 MiB", 2)
		}
		part, err := writer.CreateFormFile(name, filepath.Base(file))
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(data); err != nil {
			return nil, err
		}
		if body.Len() > 4*1024*1024 {
			return nil, fail("invalid_file", "multipart body exceeds 4 MiB", 2)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if body.Len() > 4*1024*1024 {
		return nil, fail("invalid_file", "multipart body exceeds 4 MiB", 2)
	}
	result, err := c.requestContent(ctx, "POST", path, body.Bytes(), writer.FormDataContentType())
	return json.RawMessage(result), err
}
