package shader

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type SnapshotEvidence struct {
	Path   string
	Bytes  int64
	SHA256 string
}

// Fingerprint only files retained in this task's exact evidence directories.
func snapshotEvidence(dir string, paths []string) ([]SnapshotEvidence, error) {
	var result []SnapshotEvidence
	for _, path := range paths {
		parent := filepath.Dir(path)
		allowed := false
		for r := 1; r <= 3; r++ {
			if parent == filepath.Join(dir, fmt.Sprintf("verification-evidence-%d", r)) {
				allowed = true
			}
		}
		if !allowed {
			return nil, fmt.Errorf("snapshot outside task evidence")
		}
		for _, p := range []string{dir, parent} {
			st, e := os.Lstat(p)
			if e != nil {
				return nil, e
			}
			if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("unsafe evidence parent")
			}
		}
		st, e := os.Lstat(path)
		if e != nil {
			return nil, e
		}
		if !st.Mode().IsRegular() || st.Size() < 20 || st.Size() > 64*1024*1024 {
			return nil, fmt.Errorf("unsafe evidence file")
		}
		f, e := os.Open(path)
		if e != nil {
			return nil, e
		}
		opened, e := f.Stat()
		if e != nil || !os.SameFile(st, opened) {
			f.Close()
			return nil, fmt.Errorf("snapshot replaced")
		}
		h := sha256.New()
		n, e := io.Copy(h, io.LimitReader(f, st.Size()+1))
		after, statErr := f.Stat()
		f.Close()
		if e != nil {
			return nil, e
		}
		if statErr != nil || n != st.Size() || after.Size() != st.Size() || !after.ModTime().Equal(st.ModTime()) {
			return nil, fmt.Errorf("snapshot changed")
		}
		result = append(result, SnapshotEvidence{path, n, fmt.Sprintf("%x", h.Sum(nil))})
	}
	return result, nil
}

func validateSnapshotEvidence(dir string, want []SnapshotEvidence) error {
	paths := make([]string, len(want))
	for i, v := range want {
		paths[i] = v.Path
	}
	got, e := snapshotEvidence(dir, paths)
	if e != nil {
		return e
	}
	for i, v := range got {
		if v != want[i] {
			return fmt.Errorf("snapshot evidence mismatch: %s", v.Path)
		}
	}
	return nil
}
