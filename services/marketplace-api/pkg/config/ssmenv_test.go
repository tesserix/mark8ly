package config

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestLoadSSMEnv(t *testing.T) {
	var gotToken, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken, gotQuery = r.Header.Get("X-Aws-Parameters-Secrets-Token"), r.URL.RawQuery
		if r.URL.Query().Get("name") == "/mark8ly/test/missing" {
			http.Error(w, "nope", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"Parameter":{"Name":"x","Value":"s3cret"}}`))
	}))
	defer srv.Close()
	old := ssmExtensionURL
	ssmExtensionURL = srv.URL
	defer func() { ssmExtensionURL = old }()

	t.Setenv("AWS_SESSION_TOKEN", "tok")
	t.Setenv("SSM_ENV", "SSMENV_TEST_A=/mark8ly/test/a, SSMENV_TEST_B=/mark8ly/test/b")
	t.Setenv("SSMENV_TEST_B", "already-set")
	os.Unsetenv("SSMENV_TEST_A")
	defer os.Unsetenv("SSMENV_TEST_A")

	if err := loadSSMEnv(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("SSMENV_TEST_A"); got != "s3cret" {
		t.Errorf("A = %q", got)
	}
	if got := os.Getenv("SSMENV_TEST_B"); got != "already-set" {
		t.Errorf("B overwritten: %q", got)
	}
	if gotToken != "tok" || gotQuery != "withDecryption=true&name=%2Fmark8ly%2Ftest%2Fa" {
		t.Errorf("token %q query %q", gotToken, gotQuery)
	}

	t.Setenv("SSM_ENV", "SSMENV_TEST_C=/mark8ly/test/missing")
	if err := loadSSMEnv(); err == nil {
		t.Error("a missing parameter must fail the boot")
	}
	t.Setenv("SSM_ENV", "garbage")
	if err := loadSSMEnv(); err == nil {
		t.Error("a malformed entry must fail the boot")
	}
}

func TestLoadSecretsManagerEnv(t *testing.T) {
	const arn = "arn:aws:secretsmanager:ap-south-1:737498657979:secret:/shared/development/resend/api-key-test"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/secretsmanager/get" || r.URL.Query().Get("secretId") != arn {
			t.Errorf("incorrect Secrets Manager request")
		}
		if r.Header.Get("X-Aws-Parameters-Secrets-Token") != "session-token" {
			t.Error("missing session token")
		}
		_, _ = w.Write([]byte(`{"SecretString":"synthetic-key"}`))
	}))
	defer srv.Close()
	old := ssmExtensionURL
	ssmExtensionURL = srv.URL + "/systemsmanager/parameters/get"
	defer func() { ssmExtensionURL = old }()
	t.Setenv("AWS_SESSION_TOKEN", "session-token")
	t.Setenv("SSM_ENV", "MANAGER_TEST_SECRET="+arn)
	os.Unsetenv("MANAGER_TEST_SECRET")
	defer os.Unsetenv("MANAGER_TEST_SECRET")
	if err := loadSSMEnv(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("MANAGER_TEST_SECRET") != "synthetic-key" {
		t.Error("secret was not loaded")
	}
}

func TestLoadSSMEnvRelativePaths(t *testing.T) {
	var names []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		names = append(names, r.URL.Query().Get("name"))
		_, _ = w.Write([]byte(`{"Parameter":{"Value":"v"}}`))
	}))
	defer srv.Close()
	old := ssmExtensionURL
	ssmExtensionURL = srv.URL
	defer func() { ssmExtensionURL = old }()
	for _, n := range []string{"SSMENV_REL_A", "SSMENV_REL_B"} {
		os.Unsetenv(n)
		defer os.Unsetenv(n)
	}

	t.Setenv("SSM_PREFIX", "/mark8ly/test")
	t.Setenv("SSM_ENV", "SSMENV_REL_A=auth/key,SSMENV_REL_B=/other/abs")
	if err := loadSSMEnv(); err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "/mark8ly/test/auth/key" || names[1] != "/other/abs" {
		t.Errorf("read %q", names)
	}

	os.Unsetenv("SSMENV_REL_A")
	names = nil
	t.Setenv("SSM_PREFIX", "")
	err := loadSSMEnv()
	if err == nil || !strings.Contains(err.Error(), "SSM_PREFIX") {
		t.Errorf("relative path without SSM_PREFIX: %v", err)
	}
	if len(names) != 0 {
		t.Errorf("read a bare relative path: %q", names)
	}
}

func TestCompactParameterMapping(t *testing.T) {
	t.Setenv("EXAMPLE", "existing")
	t.Setenv("SSM_ENV", "zlib:eJxzjXD0DfBxtdVPy6woKS1K1S9ILMkAAEsAB1w=")
	if err := loadSSMEnv(); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("SSM_ENV") != "EXAMPLE=/fixture/path" {
		t.Fatal("platform config needs the expanded mapping")
	}
	t.Setenv("SSM_ENV", "zlib:broken")
	if err := loadSSMEnv(); err == nil || strings.Contains(err.Error(), "broken") {
		t.Fatal("malformed spec should fail without leaking input")
	}
}
