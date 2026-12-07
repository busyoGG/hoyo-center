package launch

/*
#cgo pkg-config: sqlite3
#include <sqlite3.h>
#include <stdlib.h>
*/
import "C"
import (
	"fmt"
	"time"
	"unsafe"
)

// BackupHistory uses SQLite's online snapshot API, including committed WAL data.
func BackupHistory(source, target string) error {
	src, err := openDB(source, true)
	if err != nil {
		return err
	}
	defer src.close()
	dst, err := openDB(target, false)
	if err != nil {
		return err
	}
	defer dst.close()
	name := C.CString("main")
	defer C.free(unsafe.Pointer(name))
	b := C.sqlite3_backup_init(dst.db, name, src.db, name)
	if b == nil {
		return fmt.Errorf("cannot initialize SQLite backup")
	}
	deadline := time.Now().Add(5 * time.Second)
	var code C.int
	for {
		code = C.sqlite3_backup_step(b, 128)
		if code == C.SQLITE_DONE {
			break
		}
		if code != C.SQLITE_OK && code != C.SQLITE_BUSY && code != C.SQLITE_LOCKED {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		if code != C.SQLITE_OK {
			time.Sleep(20 * time.Millisecond)
		}
	}
	end := C.sqlite3_backup_finish(b)
	if code != C.SQLITE_DONE || end != C.SQLITE_OK {
		return fmt.Errorf("SQLite backup incomplete (%d)", int(code))
	}
	return ValidateHistory(target)
}
func ValidateHistory(path string) error {
	db, err := openDB(path, true)
	if err != nil {
		return err
	}
	defer db.close()
	rows, err := db.query("PRAGMA quick_check")
	if err != nil {
		return err
	}
	if len(rows) != 1 || len(rows[0]) != 1 || rows[0][0] != "ok" {
		return fmt.Errorf("invalid history database")
	}
	return nil
}
