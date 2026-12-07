package backup

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, root, p, body string) {
	t.Helper()
	full := filepath.Join(root, p)
	if e := os.MkdirAll(filepath.Dir(full), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(full, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestBackupRoundtripRollbackAndExclusions(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	put(t, source, "config.json", `{"region":"cn"}`)
	put(t, source, "config/appearance", "dark")
	put(t, source, "config/reminders.json", `{"Desktop":false,"Sent":{"private":1}}`)
	for _, p := range []string{"state/resources/secret.json", "shaders/private", "state/sessions/log", "config/login-secret", "state/accounts/123/chronicle/cache.json"} {
		put(t, source, p, "secret")
	}
	archive := filepath.Join(t.TempDir(), "backup.zip")
	if err := Collect(source, archive); err != nil {
		t.Fatal(err)
	}
	p, err := Inspect(target, archive)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if len(p.Manifest.Entries) != 3 {
		t.Fatal(p.Manifest)
	}
	b, _ := os.ReadFile(filepath.Join(p.Directory, "config/reminders.json"))
	if bytes.Contains(b, []byte("private")) || bytes.Contains(b, []byte("Sent")) {
		t.Fatal("notification state exported")
	}
	put(t, target, "config/appearance", "light")
	if err = apply(target, p, map[string]bool{"settings": true}, func(i int) error { return errors.New("injected failure") }); err == nil {
		t.Fatal("failure swallowed")
	}
	b, _ = os.ReadFile(filepath.Join(target, "config/appearance"))
	if string(b) != "light" {
		t.Fatal("rollback failed")
	}
	if _, err = os.Stat(filepath.Join(target, "config.json")); !os.IsNotExist(err) {
		t.Fatal("rollback left new file")
	}
	if err = Apply(target, p, map[string]bool{"settings": true}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(target, "config/appearance"))
	if string(b) != "dark" {
		t.Fatal("restore failed")
	}
	if _, err = os.Stat(filepath.Join(target, "config/reminders.json")); !os.IsNotExist(err) {
		t.Fatal("unselected category restored")
	}
	// Changed staged bytes cannot be applied after preview.
	put(t, p.Directory, "config/appearance", "tampered")
	if err = Apply(target, p, map[string]bool{"settings": true}); err == nil {
		t.Fatal("changed preview accepted")
	}
}
func TestBackupUnsafeArchivesAndSymlinks(t *testing.T) {
	for _, name := range []string{"../config.json", "/config.json", "config/../config.json", "state/sessions/test.json", "config/login.json"} {
		t.Run(name, func(t *testing.T) {
			var b bytes.Buffer
			z := zip.NewWriter(&b)
			f, _ := z.Create("manifest.json")
			f.Write([]byte(`{"Version":1,"Entries":[]}`))
			f, _ = z.Create(name)
			f.Write([]byte("{}"))
			z.Close()
			p := filepath.Join(t.TempDir(), "bad.zip")
			os.WriteFile(p, b.Bytes(), 0600)
			if _, err := Inspect(t.TempDir(), p); err == nil {
				t.Fatal("unsafe archive accepted")
			}
		})
	}
	root := t.TempDir()
	external := t.TempDir()
	put(t, external, "appearance", "dark")
	os.Symlink(external, filepath.Join(root, "config"))
	if err := Collect(root, filepath.Join(t.TempDir(), "bad.zip")); err == nil {
		t.Fatal("symlink collected")
	}
}
func TestBackupCorruptHashDuplicateAndVersion(t *testing.T) {
	for _, kind := range []string{"hash", "duplicate", "version", "symlink", "negative"} {
		t.Run(kind, func(t *testing.T) {
			raw := []byte("dark")
			h := sha256.Sum256(raw)
			m := Manifest{Version: 1, Entries: []Entry{{"config/appearance", "settings", 4, hex.EncodeToString(h[:])}}}
			if kind == "hash" {
				m.Entries[0].SHA256 = "bad"
			}
			if kind == "version" {
				m.Version = 999
			}
			if kind == "negative" {
				m.Entries[0].Size = -1
			}
			var b bytes.Buffer
			z := zip.NewWriter(&b)
			f, _ := z.Create("manifest.json")
			json.NewEncoder(f).Encode(m)
			if kind == "symlink" {
				h := &zip.FileHeader{Name: "config/appearance"}
				h.SetMode(os.ModeSymlink | 0777)
				f, _ = z.CreateHeader(h)
			} else {
				f, _ = z.Create("config/appearance")
			}
			f.Write(raw)
			if kind == "duplicate" {
				f, _ = z.Create("config/appearance")
				f.Write(raw)
			}
			z.Close()
			file := filepath.Join(t.TempDir(), "test.zip")
			os.WriteFile(file, b.Bytes(), 0600)
			if _, err := Inspect(t.TempDir(), file); err == nil {
				t.Fatal("invalid archive accepted")
			}
		})
	}
}
func TestBackupCrashRecovery(t *testing.T) {
	root := t.TempDir()
	p := "config/appearance"
	put(t, root, p, "replaced")
	put(t, root, "state/backup-transaction/original/"+p, "original")
	raw, _ := json.Marshal(transaction{Version: 1, Entries: []rollbackEntry{{p, true}, {"config.json", false}}})
	put(t, root, "state/backup-transaction/journal.json", string(raw))
	put(t, root, "config.json", "{}")
	if !Pending(root) {
		t.Fatal("pending not detected")
	}
	if err := Recover(root); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, p))
	if string(b) != "original" || Pending(root) {
		t.Fatal("crash recovery failed")
	}
	if _, err := os.Stat(filepath.Join(root, "config.json")); !os.IsNotExist(err) {
		t.Fatal("new file retained")
	}
}
func TestBackupPathAllowlist(t *testing.T) {
	for _, p := range []string{"config.json", "config/launch.json", "state/accounts/123/star-rail/prod_gf_cn-100.json"} {
		if !safePath(p) {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"../config.json", "/config.json", "config/login.json", "state/accounts/123/chronicle/cache.json", "state/accounts/123/star-rail/../secret.json"} {
		if safePath(p) {
			t.Fatal(p)
		}
	}
}
