package updater

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLaunchGuardSharesLocksAndRejectsActiveOrUnknownSessions(t *testing.T) {
	e := setup(t)
	unlock, err := reserveGame("hyg")
	must(t, err)
	cmd := Command{Operation: "set-path", Code: "hyg", Path: e.Config.Root}
	if e.Run(context.Background(), cmd, nil) == nil {
		t.Fatal("shared launch lock ignored")
	}
	unlock()
	p := filepath.Join(launchStateDir(), "sessions", uuid(), "session.json")
	for _, state := range []string{"starting", "running", "cleaning", "unknown"} {
		must(t, atomicJSON(p, map[string]any{"game": "hyg", "state": state, "created": 100}))
		if e.Run(context.Background(), cmd, nil) == nil {
			t.Fatalf("allowed modification during %s", state)
		}
	}
	for _, state := range []string{"exited", "failed"} {
		must(t, atomicJSON(p, map[string]any{"game": "hyg", "state": state, "created": 100}))
		must(t, e.Run(context.Background(), cmd, nil))
	}
	must(t, os.Remove(p))
	if exists(filepath.Join(e.Config.Root, "PetitPlanet Game")) {
		t.Fatal("set-path created game")
	}
}
