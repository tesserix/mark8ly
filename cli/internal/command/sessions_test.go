package command

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var clockNow = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func fixtureSession(slug, tenant string, expires time.Time) session {
	return session{
		APIURL:   "https://api.example.test",
		AdminURL: "https://" + slug + "-admin.example.test",
		Identity: identity{UserID: "u1", TenantID: tenant, ExpiresAt: expires.Format(time.RFC3339)},
		Store:    store{ID: "id-" + slug, Slug: slug, Name: strings.ToUpper(slug), Status: "active"},
		Token:    "tok-" + slug,
	}
}

func TestSaveRemembersEveryStoreSession(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "credentials")
	a := fixtureSession("alpha", "t1", clockNow.Add(time.Hour))
	b := fixtureSession("bravo", "t2", clockNow.Add(time.Hour))
	if err := save(dir, a); err != nil {
		t.Fatal(err)
	}
	if err := save(dir, b); err != nil {
		t.Fatal(err)
	}
	active, err := load(dir)
	if err != nil || active.Store.Slug != "bravo" {
		t.Fatalf("latest login must be active, got %+v err %v", active.Store, err)
	}
	got := cachedSessions(dir, clockNow)
	if len(got) != 2 {
		t.Fatalf("both stores must stay cached, got %d", len(got))
	}
}

func TestCachedSessionsDropExpiredEntries(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "credentials")
	if err := save(dir, fixtureSession("old", "t1", clockNow.Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	if err := save(dir, fixtureSession("fresh", "t2", clockNow.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	got := cachedSessions(dir, clockNow)
	if len(got) != 1 || got[0].Store.Slug != "fresh" {
		t.Fatalf("expired session must be pruned, got %+v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "sessions", "id-old.json")); !os.IsNotExist(err) {
		t.Fatal("expired credential file must be deleted")
	}
}

func TestStoresUseSwitchesToCachedSessionWithoutSigningIn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "credentials")
	exp := time.Now().UTC().Add(time.Hour)
	for _, s := range []session{fixtureSession("alpha", "t1", exp), fixtureSession("bravo", "t2", exp)} {
		if err := save(dir, s); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	code := runJSON(context.Background(), []string{"stores", "use", "--store", "alpha"}, strings.NewReader(""), &out, &errs, dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if strings.Contains(out.String(), "tok-alpha") {
		t.Fatal("credential leaked")
	}
	var res map[string]any
	_ = json.Unmarshal(out.Bytes(), &res)
	if res["tenant_id"] != "t1" {
		t.Fatalf("expected tenant t1, got %s", out.String())
	}
	if active, _ := load(dir); active.Store.Slug != "alpha" {
		t.Fatalf("active store = %s, want alpha", active.Store.Slug)
	}
}

func TestLogoutRemovesActiveOnlyUnlessAll(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "credentials")
	exp := time.Now().UTC().Add(time.Hour)
	for _, s := range []session{fixtureSession("alpha", "t1", exp), fixtureSession("bravo", "t2", exp)} {
		if err := save(dir, s); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	if code := runJSON(context.Background(), []string{"auth", "logout"}, strings.NewReader(""), &out, &errs, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if left := cachedSessions(dir, time.Now().UTC()); len(left) != 1 || left[0].Store.Slug != "alpha" {
		t.Fatalf("logout must keep other stores, got %+v", left)
	}
	if code := runJSON(context.Background(), []string{"auth", "logout", "--all"}, strings.NewReader(""), &out, &errs, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if left := cachedSessions(dir, time.Now().UTC()); len(left) != 0 {
		t.Fatalf("--all must clear every session, got %d", len(left))
	}
}
