package autologin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/auth/session"
	"github.com/mark8ly/marketplace-api/internal/auth/signin/audit"
)

func passkeyCtx() LoginContext {
	lc := loginCtx()
	lc.Provider = ProviderPasskey
	lc.PasskeyID = "pk-1"
	return lc
}

func TestPasskeyLoginSkipsTOTP(t *testing.T) {
	sm, _ := session.NewManager(session.Config{CookieName: "m8_test", Domain: "localhost", EncryptKey: testKey})
	fga := newFakeFGA()
	fga.SetMembership("user-1", "tenant-uuid-1")
	reg := &stubRegistry{}
	svc := NewService(Config{FGA: fga, Sessions: sm, Policy: fastPolicy, MFA: stubMFA{enabled: true}, Registry: reg})
	w := httptest.NewRecorder()

	res, err := svc.CompleteForProvider(context.Background(), w, passkeyCtx())
	if err != nil {
		t.Fatal(err)
	}
	if res.MFARequired {
		t.Error("MFARequired = true, want false for passkey")
	}
	if res.RegistrySessionID == "" || len(w.Result().Cookies()) == 0 {
		t.Errorf("no session minted: id %q cookies %d", res.RegistrySessionID, len(w.Result().Cookies()))
	}
}

func TestPasskeyLoginSkipsEmailOTPButAlerts(t *testing.T) {
	devices := &stubDevices{isNew: true}
	issuer := &stubIssuer{}
	svc := newOTPService(t, devices, issuer)

	res, err := svc.CompleteForProvider(context.Background(), httptest.NewRecorder(), passkeyCtx())
	if err != nil {
		t.Fatal(err)
	}
	if res.EmailOTPRequired {
		t.Error("EmailOTPRequired = true, want false for passkey")
	}
	if issuer.count() != 0 {
		t.Errorf("issued %d email challenges, want 0", issuer.count())
	}
	if devices.calls != 1 {
		t.Errorf("Evaluate calls = %d, want 1", devices.calls)
	}
}

func TestPasskeyLoginRecordsPasskeyID(t *testing.T) {
	sm, _ := session.NewManager(session.Config{CookieName: "m8_test", Domain: "localhost", EncryptKey: testKey})
	fga := newFakeFGA()
	fga.SetMembership("user-1", "tenant-uuid-1")
	reg := &stubRegistry{}
	svc := NewService(Config{FGA: fga, Sessions: sm, Policy: fastPolicy, Registry: reg})

	if _, err := svc.CompleteForProvider(context.Background(), httptest.NewRecorder(), passkeyCtx()); err != nil {
		t.Fatal(err)
	}
	if len(reg.created) != 1 || reg.created[0].PasskeyID != "pk-1" {
		t.Fatalf("registry rows = %+v, want one with PasskeyID pk-1", reg.created)
	}
}

func TestPasskeyLoginAuditMethod(t *testing.T) {
	events := make(chan audit.Event, 1)
	ingest := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ev audit.Event
		_ = json.NewDecoder(r.Body).Decode(&ev)
		events <- ev
	})
	sm, _ := session.NewManager(session.Config{CookieName: "m8_test", Domain: "localhost", EncryptKey: testKey})
	fga := newFakeFGA()
	fga.SetMembership("user-1", "tenant-uuid-1")
	svc := NewService(Config{FGA: fga, Sessions: sm, Policy: fastPolicy, Audit: audit.New(ingest, nil)})

	if _, err := svc.CompleteForProvider(context.Background(), httptest.NewRecorder(), passkeyCtx()); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-events:
		if got, _ := ev.Metadata["method"].(string); got != "passkey" {
			t.Fatalf("metadata.method = %q, want passkey", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for audit event")
	}
}

func TestPasswordLoginStillRequiresTOTP(t *testing.T) {
	sm, _ := session.NewManager(session.Config{CookieName: "m8_test", Domain: "localhost", EncryptKey: testKey})
	fga := newFakeFGA()
	fga.SetMembership("user-1", "tenant-uuid-1")
	svc := NewService(Config{FGA: fga, Sessions: sm, Policy: fastPolicy, MFA: stubMFA{enabled: true}})

	res, err := svc.CompleteForProvider(context.Background(), httptest.NewRecorder(), loginCtx())
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFARequired {
		t.Error("MFARequired = false, want true for password login")
	}
}

func TestPasskeyProviderWithoutPasskeyIDStillRequiresTOTP(t *testing.T) {
	sm, _ := session.NewManager(session.Config{CookieName: "m8_test", Domain: "localhost", EncryptKey: testKey})
	fga := newFakeFGA()
	fga.SetMembership("user-1", "tenant-uuid-1")
	svc := NewService(Config{FGA: fga, Sessions: sm, Policy: fastPolicy, MFA: stubMFA{enabled: true}})
	lc := passkeyCtx()
	lc.PasskeyID = ""

	res, err := svc.CompleteForProvider(context.Background(), httptest.NewRecorder(), lc)
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFARequired {
		t.Error("MFARequired = false, want true when no passkey id is given")
	}
}
