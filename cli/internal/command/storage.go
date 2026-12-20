package command

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func privateDir(dir string, create bool) error {
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fail("credential_storage", "cannot create credential directory", 1)
		}
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) && !create {
		return nil
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return fail("credential_storage", "credential directory must be a private directory (0700), not a symbolic link", 1)
	}
	return nil
}

// save makes s the active session and remembers it so the user can switch back until it expires.
func save(dir string, s session) error {
	if err := writeSession(dir, "session.json", s); err != nil {
		return err
	}
	return remember(dir, s)
}

func writeSession(dir, name string, s session) (err error) {
	if err := privateDir(dir, true); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".session-*")
	if err != nil {
		return fail("credential_storage", "cannot create credential file", 1)
	}
	defer func() {
		if removeErr := os.Remove(f.Name()); removeErr != nil && !os.IsNotExist(removeErr) {
			err = fail("credential_storage", "cannot remove temporary credential file", 1)
		}
	}()
	if err := json.NewEncoder(f).Encode(s); err != nil {
		// Preserve the write failure; deferred cleanup removes the incomplete file.
		_ = f.Close()
		return fail("credential_storage", "cannot write credential file", 1)
	}
	if err := f.Sync(); err != nil {
		// Preserve the sync failure; deferred cleanup removes the incomplete file.
		_ = f.Close()
		return fail("credential_storage", "cannot sync credential file", 1)
	}
	if err := f.Close(); err != nil {
		return fail("credential_storage", "cannot close credential file", 1)
	}
	if err := os.Rename(f.Name(), filepath.Join(dir, name)); err != nil {
		return fail("credential_storage", "cannot save credential file", 1)
	}
	return nil
}
func load(dir string) (session, error) {
	if err := privateDir(dir, false); err != nil {
		return session{}, err
	}
	return readSession(filepath.Join(dir, "session.json"))
}

func readSession(path string) (session, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return session{}, fail("not_logged_in", "run mark8ly login YOUR_ADMIN_URL first", 3)
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 32768 {
		return session{}, fail("credential_storage", "credential file must be private (0600) and regular", 1)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return session{}, fail("credential_storage", "cannot read credential file", 1)
	}
	var s session
	if err := json.Unmarshal(data, &s); err != nil || s.Token == "" || s.Identity.UserID == "" || s.Identity.TenantID == "" || s.Store.ID == "" {
		return session{}, fail("credential_storage", "credential file is invalid; sign in again", 1)
	}
	base, err := origin(s.APIURL)
	if err != nil {
		return session{}, err
	}
	s.APIURL = base
	return s, nil
}
