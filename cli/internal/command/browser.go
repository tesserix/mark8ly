package command

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

func browserLogin(ctx context.Context, admin, loginOrigin string, progress io.Writer, launch func(string) error) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", fail("login_error", "cannot create browser login key", 1)
	}
	public, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		return "", fail("login_error", "cannot encode browser login key", 1)
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", fail("login_error", "cannot create browser login state", 1)
	}
	state := base64.RawURLEncoding.EncodeToString(random)
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return "", fail("login_error", "cannot listen on loopback for browser sign-in", 1)
	}
	type outcome struct {
		token string
		err   error
	}
	result := make(chan outcome, 1)
	var consumed atomic.Bool
	// The browser fixes the loopback host and path. Only transmit the listener port.
	callback := fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 5 * time.Second}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Host != listener.Addr().String() || r.Header.Get("Origin") != loginOrigin {
			http.Error(w, "Untrusted login callback", http.StatusForbidden)
			return
		}
		if consumed.Load() {
			http.Error(w, "Login callback already used", http.StatusGone)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 40*1024)
		if err := r.ParseForm(); err != nil || len(r.PostForm["state"]) != 1 || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("state")), []byte(state)) != 1 {
			http.Error(w, "Invalid login state", http.StatusBadRequest)
			return
		}
		var value outcome
		if r.PostForm.Get("error") == "access_denied" {
			value.err = fail("login_denied", "browser sign-in was cancelled", 3)
		} else {
			token, err := decryptBrowserToken(private, r.PostForm.Get("payload"), state, admin)
			if err != nil {
				http.Error(w, "Invalid encrypted login response", http.StatusBadRequest)
				return
			}
			value.token = token
		}
		if !consumed.CompareAndSwap(false, true) {
			http.Error(w, "Login callback already used", http.StatusGone)
			return
		}
		result <- value
		message := "Mark8ly CLI connection complete. You can close this tab and return to the terminal."
		if value.err != nil {
			message = "Mark8ly CLI connection cancelled. No credential was returned."
		}
		if _, err := io.WriteString(w, message); err != nil {
			return
		}
	})
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			select {
			case result <- outcome{err: fail("login_error", "browser callback listener stopped", 6)}:
			default:
			}
		}
	}()
	defer func() {
		shutdownCtx, finish := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer finish()
		if err := server.Shutdown(shutdownCtx); err != nil {
			// Force-close an incomplete callback after the bounded graceful shutdown.
			_ = server.Close()
		}
	}()
	target, err := url.Parse(loginOrigin + "/cli/login")
	if err != nil {
		return "", fail("invalid_origin", "cannot construct browser sign-in URL", 2)
	}
	query := url.Values{"callback": {callback}, "state": {state}, "key": {base64.RawURLEncoding.EncodeToString(public)}, "admin": {admin}}
	target.RawQuery = query.Encode()
	if _, err := fmt.Fprintf(progress, "Opening browser to connect %s\n%s\n", admin, target.String()); err != nil {
		return "", fail("login_error", "cannot display browser sign-in instructions", 1)
	}
	if err := launch(target.String()); err != nil {
		if _, err := fmt.Fprintln(progress, "Could not open the browser automatically. Open the URL above to continue."); err != nil {
			return "", fail("login_error", "cannot display browser sign-in instructions", 1)
		}
	}
	select {
	case value := <-result:
		return value.token, value.err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fail("login_timeout", "browser sign-in timed out; run login again", 6)
		}
		return "", fail("login_cancelled", "browser sign-in was cancelled", 3)
	}
}

func decryptBrowserToken(private *rsa.PrivateKey, raw, state, admin string) (string, error) {
	var envelope struct {
		Version    int    `json:"version"`
		Key        string `json:"key"`
		Nonce      string `json:"nonce"`
		Ciphertext string `json:"ciphertext"`
	}
	if len(raw) > 32768 || json.Unmarshal([]byte(raw), &envelope) != nil || envelope.Version != 1 {
		return "", errors.New("invalid envelope")
	}
	keyCipher, err := base64.RawURLEncoding.DecodeString(envelope.Key)
	if err != nil {
		return "", err
	}
	key, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, private, keyCipher, []byte("mark8ly-cli-browser-v1"))
	if err != nil || len(key) != 32 {
		return "", errors.New("invalid browser key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce, err := base64.RawURLEncoding.DecodeString(envelope.Nonce)
	if err != nil || len(nonce) != gcm.NonceSize() {
		return "", errors.New("invalid nonce")
	}
	ciphertext, err := base64.RawURLEncoding.DecodeString(envelope.Ciphertext)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(state))
	if err != nil {
		return "", err
	}
	var value struct {
		Token   string `json:"token"`
		State   string `json:"state"`
		Admin   string `json:"admin_url"`
		Expires int64  `json:"expires_at"`
	}
	if json.Unmarshal(plain, &value) != nil || value.State != state || value.Admin != admin || value.Expires < time.Now().Unix() || value.Expires > time.Now().Add(90*time.Second).Unix() {
		return "", errors.New("invalid browser token binding")
	}
	return credential(strings.NewReader(value.Token), true)
}

func openBrowser(ctx context.Context, raw string) error {
	var program string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		program = "open"
		args = []string{raw}
	case "windows":
		program = "rundll32"
		args = []string{"url.dll,FileProtocolHandler", raw}
	default:
		program = "xdg-open"
		args = []string{raw}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The user's browser must outlive the login and must not block token receipt.
	command := exec.Command(program, args...)
	if err := command.Start(); err != nil {
		return err
	}
	go func() {
		// The URL is already displayed as a fallback if the desktop launcher fails.
		_ = command.Wait()
	}()
	return nil
}

func browserOrigin(admin, api, override string) (string, error) {
	if override != "" {
		return origin(override)
	}
	u, err := url.Parse(admin)
	if err != nil {
		return "", err
	}
	if match := platformAdminHost.FindStringSubmatch(u.Hostname()); match != nil {
		return "https://admin" + match[2] + "." + match[3], nil
	}
	switch api {
	case "https://admin.mark8ly.com":
		return "https://admin.mark8ly.com", nil
	case "https://admin.mark8ly.dev":
		return "https://admin.mark8ly.dev", nil
	}
	return "", fail("login_origin_required", "provide --login-origin for this development environment", 2)
}
