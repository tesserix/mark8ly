package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/platform/idperr"
	"github.com/mark8ly/marketplace-api/internal/platform/zitadeladmin"
)

func confirm(t *testing.T, svc *Service, body map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(svc, testLogger()).Register(r.Group("/internal"))
	b, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/internal/auth/password-reset/confirm", bytes.NewReader(b)))
	return w
}

func TestConfirmHandler_LinkFlowStillTakesOobCode(t *testing.T) {
	p := &fakeProvider{}
	w := confirm(t, newTestService(p), map[string]string{"oob_code": "oob-xyz", "new_password": "correct horse battery staple"})
	if w.Code != http.StatusOK || p.resetOob != "oob-xyz" {
		t.Fatalf("status %d, oob %q", w.Code, p.resetOob)
	}
}

func TestConfirmHandler_CodeFlow(t *testing.T) {
	codes := &fakeCodes{}
	svc := NewService(Config{Codes: codes, Logger: testLogger()})
	w := confirm(t, svc, map[string]string{"email": "a@example.com", "code": "123456", "new_password": "correct horse battery staple"})
	if w.Code != http.StatusOK || codes.resetCode != "123456" || codes.resetEmail != "a@example.com" {
		t.Fatalf("status %d, got %+v", w.Code, codes)
	}

	if w.Body.String() != `{"passkeys_removed":0}` {
		t.Fatalf("body %s", w.Body)
	}

	codes.resetErr = idperr.ErrInvalidOobCode
	if w := confirm(t, svc, map[string]string{"email": "a@example.com", "code": "000000", "new_password": "correct horse battery staple"}); w.Code != http.StatusGone {
		t.Fatalf("wrong code: status %d", w.Code)
	}

	codes.resetErr = zitadeladmin.NewPasswordPolicyError(zitadeladmin.RuleNoSymbol, "InvalidPasswordException", idperr.ErrWeakPassword)
	w = confirm(t, svc, map[string]string{"email": "a@example.com", "code": "123456", "new_password": "correct horse battery"})
	var got map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != http.StatusBadRequest || got["error"] != "weak_password" || got["message"] == "" || got["message"] == "Please choose a stronger password — at least 8 characters." {
		t.Fatalf("policy violation: status %d, body %v", w.Code, got)
	}

	codes.resetErr = idperr.ErrTooManyAttempts
	if w := confirm(t, svc, map[string]string{"email": "a@example.com", "code": "123456", "new_password": "correct horse battery staple"}); w.Code != http.StatusTooManyRequests {
		t.Fatalf("too many attempts: status %d", w.Code)
	}
}
