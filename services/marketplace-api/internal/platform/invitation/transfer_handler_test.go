package invitation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func transferRouter(f *acceptFixture) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewHandler(f.svc).Register(r.Group("/api/v1"), r.Group("/internal"))
	return r
}

func call(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func errCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var b struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &b)
	return b.Error
}

const base = "/internal/tenants/tid-1/ownership-transfer"

func TestTransferHandler_FullFlowAndStatuses(t *testing.T) {
	f := newAcceptFixture(t)
	r := transferRouter(f)

	if w := call(r, http.MethodPost, base, `{"uid":"uid-admin","to_email":"admin@example.com"}`); w.Code != 403 || errCode(t, w) != "not_owner" {
		t.Fatalf("non-owner start: %d %s", w.Code, w.Body)
	}
	if w := call(r, http.MethodPost, base, `{"uid":"uid-owner","to_email":"staff@example.com"}`); w.Code != 422 || errCode(t, w) != "target_not_admin" {
		t.Fatalf("staff target: %d %s", w.Code, w.Body)
	}
	w := call(r, http.MethodPost, base, `{"uid":"uid-owner","to_email":"admin@example.com"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "code_hash") || strings.Contains(w.Body.String(), "token_hash") || strings.Contains(w.Body.String(), "$2a$") {
		t.Fatalf("response leaks a hash: %s", w.Body)
	}
	if w := call(r, http.MethodPost, base, `{"uid":"uid-owner","to_email":"admin@example.com"}`); w.Code != 409 {
		t.Fatalf("second start: %d", w.Code)
	}
	if w := call(r, http.MethodGet, base, ``); w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"awaiting_code"`) {
		t.Fatalf("get: %d %s", w.Code, w.Body)
	}
	code := lastCodeTo(t, f.sender, ownerEmail)
	if w := call(r, http.MethodPost, base+"/confirm", `{"uid":"uid-owner","code":"`+wrongCode(code)+`"}`); w.Code != 422 || errCode(t, w) != "code_invalid" {
		t.Fatalf("wrong code: %d %s", w.Code, w.Body)
	}
	if w := call(r, http.MethodPost, base+"/confirm", `{"uid":"uid-owner","code":"`+code+`"}`); w.Code != 200 {
		t.Fatalf("confirm: %d %s", w.Code, w.Body)
	}
	msgs := f.sender.to(adminEmail)
	tok := tokenInURL.FindStringSubmatch(msgs[len(msgs)-1].TextBody)[1]

	if w := call(r, http.MethodGet, base+"/verify?token="+tok, ``); w.Code != 200 || !strings.Contains(w.Body.String(), `"store_name":"Bondi"`) {
		t.Fatalf("verify: %d %s", w.Code, w.Body)
	}
	if w := call(r, http.MethodGet, base+"/verify?token=nope", ``); w.Code != 410 {
		t.Fatalf("verify bad token: %d", w.Code)
	}
	if w := call(r, http.MethodPost, base+"/accept", `{"uid":"uid-staff","token":"`+tok+`"}`); w.Code != 403 || errCode(t, w) != "transfer_not_for_you" {
		t.Fatalf("wrong user accept: %d %s", w.Code, w.Body)
	}
	if w := call(r, http.MethodPost, base+"/accept", `{"uid":"uid-admin","token":"`+tok+`"}`); w.Code != 200 {
		t.Fatalf("accept: %d %s", w.Code, w.Body)
	}
	if w := call(r, http.MethodPost, base+"/accept", `{"uid":"uid-admin","token":"`+tok+`"}`); w.Code != 410 {
		t.Fatalf("second accept: %d", w.Code)
	}
	if w := call(r, http.MethodGet, base, ``); w.Code != 200 || !strings.Contains(w.Body.String(), `"data":null`) {
		t.Fatalf("get after accept: %d %s", w.Code, w.Body)
	}
}

func TestTransferHandler_CancelAndBadBody(t *testing.T) {
	f := newAcceptFixture(t)
	r := transferRouter(f)
	if w := call(r, http.MethodPost, base, `not json`); w.Code != 400 {
		t.Fatalf("bad body: %d", w.Code)
	}
	call(r, http.MethodPost, base, `{"uid":"uid-owner","to_email":"admin@example.com"}`)
	if w := call(r, http.MethodDelete, base, `{"uid":"uid-admin"}`); w.Code != 403 {
		t.Fatalf("non-owner cancel: %d", w.Code)
	}
	if w := call(r, http.MethodDelete, base, `{"uid":"uid-owner"}`); w.Code != 200 {
		t.Fatalf("cancel: %d %s", w.Code, w.Body)
	}
	if w := call(r, http.MethodDelete, base, `{"uid":"uid-owner"}`); w.Code != 410 {
		t.Fatalf("second cancel: %d", w.Code)
	}
}
