package command

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestBrowserLoginReceivesEncryptedTokenAndRejectsForeignOrigin(t *testing.T) {
	t.Parallel()
	var progress bytes.Buffer
	token, err := browserLogin(t.Context(), "https://wear-your-art-admin.mark8ly.com", "https://admin.mark8ly.com", &progress, func(rawURL string) error {
		u, err := url.Parse(rawURL)
		if err != nil {
			return err
		}
		port := u.Query().Get("callback")
		if strings.ContainsAny(port, ":/.") {
			t.Fatal("login query must only contain a port for the callback")
		}
		callback := "http://127.0.0.1:" + port + "/callback"
		state := u.Query().Get("state")
		payload := browserTestPayload(t, u, "synthetic-browser-token", state)
		post := func(origin, state, payload string) int {
			t.Helper()
			req, err := http.NewRequestWithContext(t.Context(), "POST", callback, strings.NewReader(url.Values{"state": {state}, "payload": {payload}}.Encode()))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Origin", origin)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if err := res.Body.Close(); err != nil {
				t.Fatal(err)
			}
			return res.StatusCode
		}
		if status := post("https://attacker.example", state, payload); status != 403 {
			t.Errorf("foreign origin status %d", status)
		}
		if status := post("https://admin.mark8ly.com", "wrong-state", payload); status != 400 {
			t.Errorf("wrong state status %d", status)
		}
		if status := post("https://admin.mark8ly.com", state, payload); status != 200 {
			t.Errorf("approved callback status %d", status)
		}
		if status := post("https://admin.mark8ly.com", state, payload); status != 410 {
			t.Errorf("replayed callback status %d", status)
		}
		return nil
	})
	if err != nil || token != "synthetic-browser-token" {
		t.Fatalf("browser login: token present=%v err=%v", token != "", err)
	}
	if strings.Contains(progress.String(), "synthetic-browser-token") {
		t.Fatal("browser login logged token")
	}
}

func browserTestPayload(t *testing.T, u *url.URL, token, state string) string {
	t.Helper()
	der, err := base64.RawURLEncoding.DecodeString(u.Query().Get("key"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	plain, err := json.Marshal(map[string]any{"token": token, "state": state, "admin_url": u.Query().Get("admin"), "expires_at": time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	encryptedKey, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, parsed.(*rsa.PublicKey), key, []byte("mark8ly-cli-browser-v1"))
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{"version": 1, "key": base64.RawURLEncoding.EncodeToString(encryptedKey), "nonce": base64.RawURLEncoding.EncodeToString(nonce), "ciphertext": base64.RawURLEncoding.EncodeToString(gcm.Seal(nil, nonce, plain, []byte(state)))})
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func TestBrowserLoginStopsOnCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	var progress bytes.Buffer
	_, err := browserLogin(ctx, "https://wear-your-art-admin.mark8ly.com", "https://admin.mark8ly.com", &progress, func(string) error { cancel(); return nil })
	if err == nil || ctx.Err() != context.Canceled {
		t.Fatalf("cancelled login: %v", err)
	}
}

func TestBrowserCancellationNeverReturnsCredential(t *testing.T) {
	t.Parallel()
	var progress bytes.Buffer
	token, err := browserLogin(t.Context(), "https://wear-your-art-admin.mark8ly.com", "https://admin.mark8ly.com", &progress, func(raw string) error {
		target, err := url.Parse(raw)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(t.Context(), "POST", "http://127.0.0.1:"+target.Query().Get("callback")+"/callback", strings.NewReader(url.Values{"state": {target.Query().Get("state")}, "error": {"access_denied"}}.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Origin", "https://admin.mark8ly.com")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		body, readErr := io.ReadAll(res.Body)
		closeErr := res.Body.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil {
			return closeErr
		}
		if res.StatusCode != 200 || !strings.Contains(string(body), "cancelled") {
			t.Errorf("incorrect cancellation page: %d %s", res.StatusCode, body)
		}
		return nil
	})
	var detail *failure
	if token != "" || !errors.As(err, &detail) || detail.Code != "login_denied" {
		t.Fatalf("unexpected cancellation result: token present=%v err=%v", token != "", err)
	}
}
