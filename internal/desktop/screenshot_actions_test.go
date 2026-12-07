package desktop

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestScreenshotSaveConsent(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.png"), filepath.Join(dir, "target.png")
	os.WriteFile(src, []byte("original image"), 0600)
	os.WriteFile(dst, []byte("existing image"), 0600)
	called := false
	saved, err := saveScreenshot(src, dst, func() bool { called = true; return false })
	b, _ := os.ReadFile(dst)
	if !called || saved || err != nil || !bytes.Equal(b, []byte("existing image")) {
		t.Fatal("cancelled overwrite changed destination")
	}
	saved, err = saveScreenshot(src, dst, func() bool { return true })
	b, _ = os.ReadFile(dst)
	if !saved || err != nil || !bytes.Equal(b, []byte("original image")) {
		t.Fatal(saved, err)
	}
}
func TestScreenshotDeleteConsentAndFailure(t *testing.T) {
	src := filepath.Join(t.TempDir(), "temporary.png")
	os.WriteFile(src, []byte("temporary image"), 0600)
	calls := 0
	trash := func(string) error { calls++; return nil }
	deleted, err := deleteScreenshot(src, func() bool { return false }, trash)
	if deleted || err != nil || calls != 0 {
		t.Fatal(deleted, err, calls)
	}
	deleted, err = deleteScreenshot(src, func() bool { return true }, func(string) error { calls++; return errors.New("trash unavailable") })
	if deleted || err == nil || calls != 1 {
		t.Fatal(deleted, err, calls)
	}
	if _, err = os.Stat(src); err != nil {
		t.Fatal("error path deleted original")
	}
	deleted, err = deleteScreenshot(src, func() bool { return true }, trash)
	if !deleted || err != nil || calls != 2 {
		t.Fatal(deleted, err, calls)
	}
}
