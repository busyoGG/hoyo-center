package launch

import (
	"path/filepath"
	"testing"
)

func TestBackupHistoryIncludesWAL(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.sqlite3")
	db, err := openDB(source, false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.close()
	for _, q := range []string{"PRAGMA journal_mode=WAL", "CREATE TABLE snapshot_test(value INTEGER)", "INSERT INTO snapshot_test VALUES(42)"} {
		if _, err = db.query(q); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(root, "copy.sqlite3")
	if err = BackupHistory(source, target); err != nil {
		t.Fatal(err)
	}
	copy, err := openDB(target, true)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.close()
	rows, err := copy.query("SELECT value FROM snapshot_test")
	if err != nil || len(rows) != 1 || rows[0][0] != "42" {
		t.Fatal(rows, err)
	}
}
