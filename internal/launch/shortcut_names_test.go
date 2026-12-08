package launch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestShortcutCustomNameKeywordsAndStableIdentity(t *testing.T) {
	root := t.TempDir()
	s := Shortcut{Game: "hk4e", Data: root, Executable: filepath.Join(root, "hoyo-center")}
	if e := os.WriteFile(s.Executable, []byte("fixture"), 0755); e != nil {
		t.Fatal(e)
	}
	name, err := s.Filename()
	if err != nil {
		t.Fatal(err)
	}
	s.DisplayName = "原神 ys"
	s.Keywords = []string{"ys", "My Game", "custom"}
	updated, err := s.Filename()
	if err != nil || updated != name {
		t.Fatalf("renaming changed identity: %s %v", updated, err)
	}
	body, err := s.Contents("/fixture/icon.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Name=原神 ys\n", "Keywords=原神;ys;genshin;yuanshen;My Game;custom;\n", "--launch"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	loc := Locations{Applications: filepath.Join(root, "applications"), Icons: filepath.Join(root, "icons")}
	for _, title := range []string{"原神 ys", "我的原神"} {
		s.DisplayName = title
		results, err := s.Create(loc, true, false, []byte("fixture"))
		if err != nil || len(results) != 1 || results[0].Err != nil {
			t.Fatalf("%v %v", results, err)
		}
	}
	files, err := os.ReadDir(loc.Applications)
	if err != nil || len(files) != 1 {
		t.Fatalf("duplicate entry: %v %v", files, err)
	}
	if validator, err := exec.LookPath("desktop-file-validate"); err == nil {
		if b, e := exec.Command(validator, filepath.Join(loc.Applications, name)).CombinedOutput(); e != nil {
			t.Fatalf("invalid desktop entry: %s %v", b, e)
		}
	}
	for _, game := range []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"} {
		if len(DefaultShortcutKeywords(game)) < 2 {
			t.Fatal("missing default aliases", game)
		}
	}
	s.DisplayName = "bad\nExec=bad"
	if _, err = s.Contents("/fixture/icon.jpg"); err == nil {
		t.Fatal("name injection accepted")
	}
	s.DisplayName = ""
	s.Keywords = []string{"bad;Exec=bad"}
	if _, err = s.Contents("/fixture/icon.jpg"); err == nil {
		t.Fatal("keyword separator accepted")
	}
}
