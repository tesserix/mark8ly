package config

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// ssmExtensionURL is the AWS Parameters and Secrets Lambda Extension's local endpoint.
var ssmExtensionURL = "http://localhost:2773/systemsmanager/parameters/get"

// loadSSMEnv sets environment variables from SSM parameters or plain Secrets Manager ARNs through the
// Parameters and Secrets Lambda Extension. SSM_ENV lists NAME=/parameter/path pairs separated
// by commas (a path not starting with "/" or "arn:" is relative to SSM_PREFIX); it is set
// only on Lambda (Fargate injects the same parameters natively), so this is a no-op everywhere else. A variable that is already set is left alone. Values are never
// logged or put in errors.
func loadSSMEnv() error {
	spec := strings.TrimSpace(os.Getenv("SSM_ENV"))
	if encoded, ok := strings.CutPrefix(spec, "zlib:"); ok {
		invalid := errors.New("SSM_ENV: invalid compressed parameter mapping")
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return invalid
		}
		r, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			return invalid
		}
		const max = 64 * 1024
		mapping, readErr := io.ReadAll(io.LimitReader(r, max+1))
		if closeErr := r.Close(); readErr != nil || closeErr != nil || len(mapping) == 0 || len(mapping) > max {
			return invalid
		}
		spec = string(mapping)
		// The embedded platform loader also reads the same path mapping later.
		if err = os.Setenv("SSM_ENV", spec); err != nil {
			return invalid
		}
	}
	if spec == "" {
		return nil
	}
	client := &http.Client{Timeout: 5 * time.Second}
	for _, pair := range strings.Split(spec, ",") {
		name, path, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || name == "" || path == "" {
			return fmt.Errorf("SSM_ENV: malformed entry %q", pair)
		}
		path, err := ssmPath(name, path)
		if err != nil {
			return err
		}
		if _, set := os.LookupEnv(name); set {
			continue
		}
		endpoint := ssmExtensionURL + "?withDecryption=true&name=" + url.QueryEscape(path)
		secret := strings.HasPrefix(path, "arn:aws:secretsmanager:")
		if secret {
			target, err := url.Parse(ssmExtensionURL)
			if err != nil {
				return err
			}
			target.Path = "/secretsmanager/get"
			target.RawQuery = url.Values{"secretId": {path}}.Encode()
			endpoint = target.String()
		}
		req, err := http.NewRequest(http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Aws-Parameters-Secrets-Token", os.Getenv("AWS_SESSION_TOKEN"))
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("SSM_ENV: read %s for %s: %w", path, name, err)
		}
		var body struct {
			Parameter    struct{ Value string }
			SecretString string
		}
		err = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("SSM_ENV: read %s for %s: status %d", path, name, resp.StatusCode)
		}
		if err != nil {
			return fmt.Errorf("SSM_ENV: decode %s for %s: %w", path, name, err)
		}
		value := body.Parameter.Value
		if secret {
			value = body.SecretString
		}
		if value == "" {
			return fmt.Errorf("SSM_ENV: empty value for %s", name)
		}
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return nil
}

// ssmPath resolves an SSM_ENV path: absolute paths and ARNs are used as-is, anything else is
// relative to SSM_PREFIX, which must then be set (a bare relative name would read the wrong parameter).
func ssmPath(name, path string) (string, error) {
	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, "arn:") {
		return path, nil
	}
	prefix := strings.TrimSuffix(strings.TrimSpace(os.Getenv("SSM_PREFIX")), "/")
	if !strings.HasPrefix(prefix, "/") {
		return "", fmt.Errorf("SSM_ENV: %s has a path relative to SSM_PREFIX, but SSM_PREFIX is unset or not absolute", name)
	}
	return prefix + "/" + path, nil
}
