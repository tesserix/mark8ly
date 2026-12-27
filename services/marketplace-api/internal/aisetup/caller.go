package aisetup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/mark8ly/onboard"
)

// RouterCaller runs onboard.Apply through the admin API's own router, in
// process, as the seller who started the run: the same validation, rate limits
// and audit as the admin and the CLI.
type RouterCaller struct {
	Handler                         http.Handler
	Base                            string // e.g. /api/v1/admin/stores/<id>/
	Secret, UserID, TenantID, Email string
	HTTP                            *http.Client // for the signed upload PUT
	Sleep                           func(time.Duration)
}

var _ onboard.Caller = (*RouterCaller)(nil)

type apiError struct {
	Status  int
	Code    string `json:"error"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return fmt.Sprintf("%s (%d)", e.Message, e.Status) }

func (c *RouterCaller) do(ctx context.Context, method, rel string, body any) (json.RawMessage, error) {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	for attempt := 1; ; attempt++ {
		req := httptest.NewRequest(method, c.Base+rel, bytes.NewReader(raw)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Auth", c.Secret)
		req.Header.Set("X-User-Id", c.UserID)
		req.Header.Set("X-Tenant-Id", c.TenantID)
		if c.Email != "" {
			req.Header.Set("X-User-Email", c.Email)
		}
		rec := httptest.NewRecorder()
		c.Handler.ServeHTTP(rec, req)
		if rec.Code < 300 {
			return rec.Body.Bytes(), nil
		}
		e := &apiError{Status: rec.Code}
		_ = json.Unmarshal(rec.Body.Bytes(), e)
		if e.Message == "" {
			e.Message = strings.TrimSpace(rec.Body.String())
		}
		// Same backoff as the CLI: the admin API's per-tenant limits apply to setup too.
		if rec.Code == http.StatusTooManyRequests && attempt < 4 {
			c.Sleep(time.Duration(attempt*attempt) * 2 * time.Second)
			continue
		}
		return nil, e
	}
}

func (c *RouterCaller) Call(ctx context.Context, method, rel string, body any) (json.RawMessage, error) {
	return c.do(ctx, method, rel, body)
}

func (c *RouterCaller) put(ctx context.Context, signed string, data []byte, contentType string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, signed, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("upload refused (%d)", res.StatusCode)
	}
	return nil
}

func (c *RouterCaller) UploadProductImage(ctx context.Context, productID, filename string, data []byte, contentType string, position int) error {
	digest := sha256.Sum256(data)
	base := "products/" + url.PathEscape(productID) + "/media"
	raw, err := c.do(ctx, "POST", base+"/upload-url", map[string]any{"filename": filename, "content_type": contentType, "content_hash": hex.EncodeToString(digest[:])})
	if err != nil {
		return err
	}
	var signed struct {
		URL        string `json:"url"`
		StorageKey string `json:"storage_key"`
	}
	if json.Unmarshal(raw, &signed) != nil || signed.StorageKey == "" || signed.URL == "" {
		return fmt.Errorf("invalid upload authorization")
	}
	if err := c.put(ctx, signed.URL, data, contentType); err != nil {
		return err
	}
	target, _ := url.Parse(signed.URL)
	target.RawQuery, target.ForceQuery = "", false
	_, err = c.do(ctx, "POST", base, map[string]any{"storage_key": signed.StorageKey, "url": target.String(), "alt": "", "position": position, "media_type": "image"})
	return err
}

func (c *RouterCaller) UploadBrandingAsset(ctx context.Context, kind, filename string, data []byte, contentType string) (string, error) {
	raw, err := c.do(ctx, "POST", "branding/upload-url", map[string]string{"filename": filename, "content_type": contentType, "kind": kind})
	if err != nil {
		return "", err
	}
	var signed struct {
		URL       string `json:"upload_url"`
		PublicURL string `json:"public_url"`
		Key       string `json:"storage_key"`
	}
	if json.Unmarshal(raw, &signed) != nil || signed.Key == "" {
		return "", fmt.Errorf("invalid branding upload authorization")
	}
	if err := c.put(ctx, signed.URL, data, contentType); err != nil {
		return "", err
	}
	return signed.PublicURL, nil
}
