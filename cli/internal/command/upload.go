package command

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func uploadImage(ctx context.Context, c *client, s session, productID, file, alt string, position int) (json.RawMessage, error) {
	if !pathSegment.MatchString(productID) || position < 0 {
		return nil, fail("usage", "upload requires --product ID and a nonnegative --position", 2)
	}
	data, contentType, err := readImage(file)
	if err != nil {
		return nil, err
	}
	return uploadImageData(ctx, c, s, productID, filepath.Base(file), data, contentType, alt, position)
}

// uploadImageData uploads image bytes already read and type-checked by the caller.
func uploadImageData(ctx context.Context, c *client, s session, productID, filename string, data []byte, contentType, alt string, position int) (json.RawMessage, error) {
	if !pathSegment.MatchString(productID) || position < 0 {
		return nil, fail("usage", "upload requires --product ID and a nonnegative --position", 2)
	}
	digest := sha256.Sum256(data)
	body, err := json.Marshal(map[string]any{"filename": filename, "content_type": contentType, "content_hash": hex.EncodeToString(digest[:])})
	if err != nil {
		return nil, err
	}
	base := "/api/cli/stores/" + url.PathEscape(s.Store.ID) + "/products/" + url.PathEscape(productID) + "/media"
	raw, err := c.request(ctx, "POST", base+"/upload-url", body)
	if err != nil {
		return nil, err
	}
	var signed struct {
		URL        string `json:"url"`
		StorageKey string `json:"storage_key"`
	}
	if json.Unmarshal(raw, &signed) != nil || signed.StorageKey == "" {
		return nil, fail("invalid_response", "invalid upload authorization", 1)
	}
	if err := transferImage(ctx, c, s, signed.URL, signed.StorageKey, data, contentType); err != nil {
		return nil, err
	}
	target, _ := url.Parse(signed.URL)
	target.RawQuery = ""
	target.ForceQuery = false
	body, err = json.Marshal(map[string]any{"storage_key": signed.StorageKey, "url": target.String(), "alt": alt, "position": position, "media_type": "image"})
	if err != nil {
		return nil, err
	}
	raw, err = c.request(ctx, "POST", base, body)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func readImage(file string) ([]byte, string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, "", fail("invalid_image", "cannot open image file", 2)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 20*1024*1024+1))
	if err != nil || len(data) > 20*1024*1024 {
		return nil, "", fail("invalid_image", "image exceeds 20 MiB or cannot be read", 2)
	}
	contentType := http.DetectContentType(data)
	if contentType != "image/png" && contentType != "image/jpeg" && contentType != "image/webp" {
		return nil, "", fail("invalid_image", "upload supports PNG, JPEG and WebP images", 2)
	}
	return data, contentType, nil
}

func transferImage(ctx context.Context, c *client, s session, signedURL, key string, data []byte, contentType string) error {
	target, err := url.Parse(signedURL)
	api, _ := url.Parse(c.base)
	local := api.Hostname() == "127.0.0.1" || api.Hostname() == "localhost"
	allowedLocal := local && target != nil && target.Scheme == "http" && (target.Hostname() == "127.0.0.1" || target.Hostname() == "localhost")
	if err != nil || target == nil || target.User != nil || target.Fragment != "" || (!allowedLocal && (target.Scheme != "https" || !strings.HasSuffix(target.Hostname(), ".amazonaws.com") || !strings.Contains(target.Hostname(), ".s3."))) || target.Path != "/"+key || (s.Identity.TenantID != "" && !strings.HasPrefix(key, "tenants/"+s.Identity.TenantID+"/")) {
		return fail("invalid_response", "untrusted upload destination", 1)
	}
	req, err := http.NewRequestWithContext(ctx, "PUT", target.String(), bytes.NewReader(data))
	if err != nil {
		return fail("upload_failed", "cannot construct upload", 6)
	}
	req.Header.Set("Content-Type", contentType)
	transport := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := transport.Do(req)
	if err != nil {
		return fail("upload_failed", "image upload interrupted; no attachment was created", 6)
	}
	_ = res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fail("upload_failed", "image storage refused upload; no attachment was created", 6)
	}
	return nil
}

func uploadBrandingImage(ctx context.Context, c *client, s session, kind, file string) (json.RawMessage, error) {
	fields := map[string]string{"logo": "logo_url", "favicon": "favicon_url", "hero": "hero_image_url"}
	field, ok := fields[kind]
	if !ok {
		return nil, fail("usage", "branding upload --kind must be logo, favicon or hero", 2)
	}
	data, contentType, err := readImage(file)
	if err != nil {
		return nil, err
	}
	public, err := brandingAssetURL(ctx, c, s, kind, filepath.Base(file), data, contentType)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]string{field: public})
	if err != nil {
		return nil, err
	}
	raw, err := c.request(ctx, "PUT", "/api/cli/stores/"+url.PathEscape(s.Store.ID)+"/branding", body)
	return json.RawMessage(raw), err
}

// brandingAssetURL uploads one branding image and returns its verified public URL; it saves nothing.
func brandingAssetURL(ctx context.Context, c *client, s session, kind, filename string, data []byte, contentType string) (string, error) {
	body, err := json.Marshal(map[string]string{"filename": filename, "content_type": contentType, "kind": kind})
	if err != nil {
		return "", err
	}
	raw, err := c.request(ctx, "POST", "/api/cli/stores/"+url.PathEscape(s.Store.ID)+"/branding/upload-url", body)
	if err != nil {
		return "", err
	}
	var signed struct {
		URL       string `json:"upload_url"`
		PublicURL string `json:"public_url"`
		Key       string `json:"storage_key"`
	}
	if json.Unmarshal(raw, &signed) != nil || signed.Key == "" {
		return "", fail("invalid_response", "invalid branding upload authorization", 1)
	}
	public, err := url.Parse(signed.PublicURL)
	if err != nil || public.Scheme != "https" || public.User != nil || public.RawQuery != "" || public.Fragment != "" || (public.Host != "cdn.dev.mark8ly.com" && public.Host != "cdn.mark8ly.com") || public.Path != "/"+signed.Key {
		return "", fail("invalid_response", "untrusted public media URL", 1)
	}
	if err := transferImage(ctx, c, s, signed.URL, signed.Key, data, contentType); err != nil {
		return "", err
	}
	return public.String(), nil
}
