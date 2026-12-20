package command

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const sessionsDir = "sessions"

func cachePath(dir, storeID string) string {
	return filepath.Join(dir, sessionsDir, storeID+".json")
}

func remember(dir string, s session) error {
	if strings.ContainsAny(s.Store.ID, "/\\") || s.Store.ID == "" {
		return fail("credential_storage", "store ID cannot name a credential file", 1)
	}
	sub := filepath.Join(dir, sessionsDir)
	if err := privateDir(sub, true); err != nil {
		return err
	}
	return writeSession(sub, s.Store.ID+".json", s)
}

func expired(s session, now time.Time) bool {
	t, err := time.Parse(time.RFC3339, s.Identity.ExpiresAt)
	return err == nil && !t.After(now)
}

// cachedSessions returns the unexpired remembered sessions, deleting expired ones.
func cachedSessions(dir string, now time.Time) []session {
	entries, err := os.ReadDir(filepath.Join(dir, sessionsDir))
	if err != nil {
		return nil
	}
	var out []session
	for _, e := range entries {
		path := filepath.Join(dir, sessionsDir, e.Name())
		s, err := readSession(path)
		if err != nil {
			continue
		}
		if expired(s, now) {
			_ = os.Remove(path)
			continue
		}
		out = append(out, s)
	}
	return out
}

// switchTo makes the remembered session for selector (slug or store ID) active.
func switchTo(dir, selector string, now time.Time) (session, bool, error) {
	if selector == "" {
		return session{}, false, nil
	}
	for _, s := range cachedSessions(dir, now) {
		if s.Store.ID == selector || s.Store.Slug == selector {
			if err := writeSession(dir, "session.json", s); err != nil {
				return session{}, false, err
			}
			return s, true, nil
		}
	}
	return session{}, false, nil
}

func forget(dir, storeID string) error {
	if err := os.Remove(cachePath(dir, storeID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func forgetAll(dir string) error {
	return os.RemoveAll(filepath.Join(dir, sessionsDir))
}

func sessionSummaries(dir, activeID string, now time.Time) []map[string]any {
	var out []map[string]any
	for _, s := range cachedSessions(dir, now) {
		out = append(out, map[string]any{"store": s.Store, "tenant_id": s.Identity.TenantID, "expires_at": s.Identity.ExpiresAt, "active": s.Store.ID == activeID})
	}
	return out
}
