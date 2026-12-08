package shader

import (
	"context"
	"os"
	"testing"
)

// Explicit opt-in only. This downloads/builds tools, but never reads a game or starts Wine.
func TestFirstBuildToolsColdLocal(t *testing.T) {
	root := os.Getenv("HOYO_FIRSTBUILD_TEST_ROOT")
	if root == "" {
		t.Skip("isolated local preparation opt-in")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	tools, err := prepareFirstBuildTools(context.Background(), root, func(p Progress) { t.Log(p.Phase) })
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("tools ready: %s", tools.Source)
}
