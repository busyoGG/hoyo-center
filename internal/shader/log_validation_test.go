package shader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLogValidationRejectsAmbiguousAndOverflowCounters(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		ok         bool
	}{
		{"normal", "RESULT total=1 failed=0\nhits = 2, misses = 0\n", true},
		{"extra-failure", "RESULT total=1 failed=0\nRESULT total=1 failed=1\nhits = 2, misses = 0", false},
		{"extra-success", "RESULT total=1 failed=0\nRESULT total=1 failed=0\nhits = 2, misses = 0", false},
		{"hit-overflow", "RESULT total=1 failed=0\nhits = 99999999999999999999999999999, misses = 0", false},
		{"miss-overflow", "RESULT total=1 failed=0\nhits = 2, misses = 99999999999999999999999999999", false},
		{"aux-miss", "RESULT total=1 failed=0\nhits = 2, misses = 0\nhits = 0, misses = 1", false},
		{"no-stats", "RESULT total=1 failed=0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "log")
			if err := os.WriteFile(p, []byte(tc.text), 0600); err != nil {
				t.Fatal(err)
			}
			if err := checkLog(p, 1, true); (err == nil) != tc.ok {
				t.Fatalf("ok=%v err=%v", tc.ok, err)
			}
		})
	}
}
