package shader

import (
	"github.com/busyoGG/hoyo-center/internal/launch"
	"testing"
)

func bindingProfile() launch.Profile {
	c := launch.NewCompatibility()
	c.Runner = launch.Proton
	c.Tool = "/fixture/proton"
	c.Prefix = "/fixture/prefix"
	c.Executable = "/fixture/game.exe"
	return launch.Profile{ID: "profile-one", Game: "hk4e", Name: "fixture", Method: launch.Method{Kind: "compatibility", Compatibility: c}}
}

func TestProfileBindingRejectsChangedProfileAndLibrary(t *testing.T) {
	original := bindingProfile()
	id := Identity{Game: "hk4e", Driver: "fixture"}
	binding, err := BindProfile(original, id)
	if err != nil {
		t.Fatal(err)
	}
	if err = binding.Check(original, id); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"id", "game", "tool", "prefix", "exe", "env", "driver"} {
		t.Run(field, func(t *testing.T) {
			p := bindingProfile()
			current := id
			switch field {
			case "id":
				p.ID = "profile-two"
			case "game":
				p.Game = "hkrpg"
			case "tool":
				p.Method.Tool = "/other/proton"
			case "prefix":
				p.Method.Prefix = "/other/prefix"
			case "exe":
				p.Method.Executable = "/other/game.exe"
			case "env":
				p.Method.Environment["MESA_SHADER_CACHE_DISABLE"] = "1"
			case "driver":
				current.Driver = "new"
			}
			if err := binding.Check(p, current); err == nil {
				t.Fatal("accepted stale consent")
			}
			snap := launch.Snapshot{Profile: p, Command: launch.Command{Argv: []string{"not-run"}}}
			got, err := PrepareBoundLaunchSnapshot(snap, true, binding, Installation{}, "/missing", "/missing", current)
			if err == nil || len(got.Command.Argv) > 0 {
				t.Fatal("returned executable snapshot on mismatch")
			}
		})
	}
}

func TestDisabledBindingDoesNotRequireConsent(t *testing.T) {
	snap := launch.Snapshot{Command: launch.Command{Argv: []string{"not-run"}}}
	got, err := PrepareBoundLaunchSnapshot(snap, false, ProfileBinding{}, Installation{}, "/missing", "/missing", Identity{})
	if err != nil || len(got.Command.Argv) != 1 {
		t.Fatal(got, err)
	}
	p := bindingProfile()
	p.Game = "nap"
	if _, err = BindProfile(p, Identity{Game: "nap"}); err == nil {
		t.Fatal("accepted unsupported backend")
	}
	p = bindingProfile()
	p.Method.Kind = "script"
	if _, err = BindProfile(p, Identity{Game: "hk4e"}); err == nil {
		t.Fatal("accepted opaque script")
	}
}
