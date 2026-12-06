package launch

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestSnapshotPreparationBeforeSessionAndService(t *testing.T) {
	for _, fail := range []bool{true, false} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			m, f := testManager(t)
			p := ScriptProfile("hk4e")
			p.Method.Script = putFile(t, filepath.Join(m.Root, "not-run-script"), "#!/bin/sh\nexit 99\n", 0700)
			if err := m.SaveProfile(p); err != nil {
				t.Fatal(err)
			}
			called := false
			m.PrepareSnapshot = func(s Snapshot) (Snapshot, error) {
				called = true
				if s.Profile.ID != p.ID || len(s.Command.Argv) == 0 {
					t.Fatal("called before building snapshot")
				}
				if fail {
					return Snapshot{}, fmt.Errorf("invalid prewarm receipt")
				}
				s.Command.Environment["TEST_PREPARED"] = "yes"
				return s, nil
			}
			session, err := m.Start("hk4e", p.ID)
			if !called {
				t.Fatal("hook not called")
			}
			if fail {
				if err == nil || session != nil || len(f.starts) > 0 {
					t.Fatal("started despite validation failure", err)
				}
				dirs, _ := filepath.Glob(filepath.Join(m.sessionRoot(), "*", "snapshot.json"))
				if len(dirs) > 0 {
					t.Fatal("persisted rejected snapshot")
				}
			} else {
				if err != nil || session == nil || len(f.starts) != 1 {
					t.Fatal("did not continue after preparation", err)
				}
				var snap Snapshot
				if err = readJSON(filepath.Join(m.sessionRoot(), session.ID, "snapshot.json"), &snap); err != nil {
					t.Fatal(err)
				}
				if snap.Command.Environment["TEST_PREPARED"] != "yes" {
					t.Fatal("lost prepared environment")
				}
			}
		})
	}
}
