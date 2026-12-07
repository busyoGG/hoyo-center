package apppaths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompletedMigrationIgnoresRecreatedLegacySalt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for key, dir := range map[string]string{"XDG_CONFIG_HOME": ".config", "XDG_STATE_HOME": ".local/state", "XDG_DATA_HOME": ".local/share", "XDG_CACHE_HOME": ".cache"} {
		t.Setenv(key, filepath.Join(home, dir))
	}
	old := filepath.Join(home, ".local/share/hoyo-center/mediakeys/v1/salt")
	current := filepath.Join(Data(), "mediakeys/v1/salt")
	for p, value := range map[string]string{Path("storage-migrated.json"): "{}", old: "recreated-old-salt", current: "authoritative-salt"} {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if root, err := Prepare(""); err != nil || root != Root() {
			t.Fatal(root, err)
		}
	}
	for p, want := range map[string]string{old: "recreated-old-salt", current: "authoritative-salt"} {
		b, err := os.ReadFile(p)
		if err != nil || string(b) != want {
			t.Fatal("modified salt", p, err)
		}
	}
}
