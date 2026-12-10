package command

import (
	"context"
	"net/http"
	"time"
)

func checkBrowserSupport(ctx context.Context, loginOrigin, apiOrigin string) error {
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for _, probe := range []struct {
		url, code, message string
		status             int
		protocol           bool
	}{
		{loginOrigin + "/cli/login", "browser_login_unavailable", "this admin deployment does not support browser CLI login yet; deploy the updated admin app with /cli/login, then retry", http.StatusOK, true},
		{apiOrigin + "/api/cli/context", "cli_api_unavailable", "this API deployment does not expose the protected CLI context endpoint; deploy the updated admin app with its CLI API bridge, then retry", http.StatusUnauthorized, false},
	} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, probe.url, nil)
		if err != nil {
			return fail(probe.code, probe.message, 5)
		}
		response, err := client.Do(req)
		if err != nil {
			return fail(probe.code, "cannot verify CLI login support; check connectivity, TLS and the admin/API deployment, then retry", 5)
		}
		_ = response.Body.Close()
		if response.StatusCode != probe.status || (probe.protocol && response.Header.Get("X-Mark8ly-CLI-Protocol") != "1") {
			return fail(probe.code, probe.message, 5)
		}
	}
	return nil
}
