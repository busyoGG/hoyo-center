package shader

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompleteGraphicsChainShapes(t *testing.T) {
	root := t.TempDir()
	data := []byte("shape fixture")
	h := fmt.Sprintf("%x", sha256.Sum256(data))
	if err := os.WriteFile(filepath.Join(root, h+".dxbc"), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		shape string
		ok    bool
	}{
		{"vs,ps", true}, {"vs,gs,ps", true}, {"vs,hs,ds,ps", true}, {"vs,hs,ds,gs,ps", true},
		{"ps,vs", false}, {"gs,ps", false}, {"vs,hs,ps", false}, {"vs,ds,ps", false}, {"vs,cs,ps", false}, {"vs,ps,ps", false},
	} {
		t.Run(tc.shape, func(t *testing.T) {
			parts := []string{}
			for _, s := range strings.Split(tc.shape, ",") {
				parts = append(parts, s+"="+h)
			}
			if err := os.WriteFile(filepath.Join(root, "pre-raster-chains.txt"), []byte(strings.Join(parts, " ")), 0600); err != nil {
				t.Fatal(err)
			}
			_, _, _, err := archive(root)
			if (err == nil) != tc.ok {
				t.Fatalf("shape %s: %v", tc.shape, err)
			}
		})
	}
}
