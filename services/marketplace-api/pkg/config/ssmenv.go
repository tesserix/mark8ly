package config

import (
	"encoding/json"
	"fmt"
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
// by commas; it is set only on Lambda (Fargate injects the same parameters natively), so this
// is a no-op everywhere else. A variable that is already set is left alone. Values are never
// logged or put in errors.
func loadSSMEnv() error {
	spec := strings.TrimSpace(os.Getenv("SSM_ENV"))
	if spec == "" {
		return nil
	}
	client := &http.Client{Timeout: 5 * time.Second}
	for _, pair := range strings.Split(spec, ",") {
		name, path, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || name == "" || path == "" {
			return fmt.Errorf("SSM_ENV: malformed entry %q", pair)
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
