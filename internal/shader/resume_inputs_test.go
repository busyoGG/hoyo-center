package shader

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeInputsRejectLinkedFiles(t *testing.T) {
	for _, target := range []string{"batch", "dxbc"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			outside := t.TempDir()
			blob := []byte("fixture bytes; no GPU input")
			hash := fmt.Sprintf("%x", sha256.Sum256(blob))
			lines := []string{"vs=" + hash}
			batch := filepath.Join(dir, "batch-0000.txt")
			if e := os.WriteFile(batch, []byte(lines[0]+"\n"), 0600); e != nil {
				t.Fatal(e)
			}
			if e := os.Mkdir(filepath.Join(dir, "dxbc"), 0700); e != nil {
				t.Fatal(e)
			}
			dxbc := filepath.Join(dir, "dxbc", hash+".dxbc")
			if e := os.WriteFile(dxbc, blob, 0600); e != nil {
				t.Fatal(e)
			}
			files := map[string]string{hash: "unused-source"}
			if e := validateResumeInputs(dir, lines, files); e != nil {
				t.Fatal(e)
			}
			path := batch
			if target == "dxbc" {
				path = dxbc
			}
			content, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			external := filepath.Join(outside, "same-bytes")
			if e = os.WriteFile(external, content, 0600); e != nil {
				t.Fatal(e)
			}
			if e = os.Remove(path); e != nil {
				t.Fatal(e)
			}
			if e = os.Symlink(external, path); e != nil {
				t.Fatal(e)
			}
			if e = validateResumeInputs(dir, lines, files); e == nil {
				t.Fatal("followed linked resume input")
			}
			got, e := os.ReadFile(external)
			if e != nil || string(got) != string(content) {
				t.Fatal("external source changed", e)
			}
		})
	}
}
