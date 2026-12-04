package launch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This subprocess is the only executed test payload: it cannot launch a game,
// Wine, a Prefix, a shell, or a user script.
func TestControlledPayload(t *testing.T) {
	if os.Getenv("HOYO_LAUNCH_CONTROLLED_PAYLOAD") != "1" {
		return
	}
	fmt.Println("controlled stdout")
	fmt.Fprintln(os.Stderr, "controlled stderr")
	if os.Getenv("HOYO_CENTER_EXIT_REASON") != "" {
		fmt.Println(os.Getenv("HOYO_CENTER_EXIT_REASON"), os.Getenv("HOYO_CENTER_EXIT_CODE"))
	}
	if os.Getenv("CONTROLLED_EXIT") != "" {
		os.Exit(7)
	}
	os.Exit(0)
}
func TestExecLogsDPIAndHeadlessFlags(t *testing.T) {
	m, _ := testManager(t)
	dir := filepath.Join(m.sessionRoot(), "controlled")
	payload := Command{Argv: []string{os.Args[0], "-test.run=^TestControlledPayload$"}, Cwd: m.Root, Environment: map[string]string{"HOYO_LAUNCH_CONTROLLED_PAYLOAD": "1"}}
	snap := Snapshot{Profile: Profile{Method: Method{Kind: "script"}}, Command: payload, Post: &payload}
	s := Session{ID: "controlled", Game: "nap", State: Exited, ProfileName: "payload", Created: now()}
	reason := "forced"
	code := 9
	s.ExitReason = &reason
	s.ExitCode = &code
	if e := privateJSON(filepath.Join(dir, "snapshot.json"), snap); e != nil {
		t.Fatal(e)
	}
	if e := privateJSON(filepath.Join(dir, "session.json"), s); e != nil {
		t.Fatal(e)
	}
	exit, e := ExecPart(dir, "game")
	if e != nil || exit != 0 {
		t.Fatal(exit, e)
	}
	if !exists(filepath.Join(dir, "game-started.json")) {
		t.Fatal("no started marker")
	}
	exit, e = ExecPart(dir, "post")
	if e != nil || exit != 0 {
		t.Fatal(exit, e)
	}
	text, e := m.Logs("nap")
	if e != nil || !strings.Contains(text, "controlled stderr") || !strings.Contains(text, "forced 9") {
		t.Fatal(text, e)
	}
	failing := payload
	failing.Environment = map[string]string{"HOYO_LAUNCH_CONTROLLED_PAYLOAD": "1", "CONTROLLED_EXIT": "1"}
	snap.DPISetup = &failing
	_ = os.Remove(filepath.Join(dir, "game-started.json"))
	if e = privateJSON(filepath.Join(dir, "snapshot.json"), snap); e != nil {
		t.Fatal(e)
	}
	exit, e = ExecPart(dir, "game")
	if e == nil || exit != 7 || exists(filepath.Join(dir, "game-started.json")) {
		t.Fatal(exit, e)
	}
	log := &rotatingLog{path: filepath.Join(dir, "rotate.log"), limit: 8}
	_, _ = log.Write([]byte("12345678"))
	_, _ = log.Write([]byte("9"))
	b, _ := os.ReadFile(log.path + ".1")
	if string(b) != "12345678" {
		t.Fatal(string(b))
	}
	for _, args := range [][]string{{"--launch", "bad"}, {"--launch", "nap", "--launch", "nap"}, {"--launch", "nap", "--data-dir", "relative"}, {"--launch", "nap", "--profile"}} {
		if _, e = ParseRequest(args, m.Root); e == nil {
			t.Fatal(args)
		}
	}
	req, e := ParseRequest([]string{"--profile", "id", "--launch", "nap", "--data-dir", m.Root}, "/unused")
	if e != nil || req.Profile != "id" {
		t.Fatal(req, e)
	}
	if handled, _, _ := HandleArgs([]string{"--launch-exec"}, m.Root); !handled {
		t.Fatal("internal flag missed")
	}
	if handled, _, _ := HandleArgs(nil, m.Root); handled {
		t.Fatal("GUI startup consumed")
	}
}
func TestShortcutEscapingAndOwnership(t *testing.T) {
	d := t.TempDir()
	exe := putFile(t, filepath.Join(d, "app % name"), "not run", 0755)
	s := Shortcut{Game: "nap", Data: d, Executable: exe}
	loc := Locations{Applications: filepath.Join(d, "applications"), Desktop: filepath.Join(d, "desktop"), Icons: filepath.Join(d, "icons")}
	results, e := s.Create(loc, true, true, []byte("icon substitute"))
	if e != nil || len(results) != 2 {
		t.Fatal(results, e)
	}
	for _, r := range results {
		if r.Err != nil {
			t.Fatal(r)
		}
		b, e := os.ReadFile(r.Path)
		if e != nil || !strings.Contains(string(b), "%%") || !strings.Contains(string(b), "/usr/bin/env") || !strings.Contains(string(b), "--launch") {
			t.Fatal(string(b), e)
		}
	}
	_ = os.WriteFile(results[0].Path, []byte("unowned"), 0644)
	results, e = s.Create(loc, true, false, nil)
	if e != nil || results[0].Err == nil {
		t.Fatal(results, e)
	}
	b, _ := os.ReadFile(results[0].Path)
	if string(b) != "unowned" {
		t.Fatal("overwrote unowned shortcut")
	}
	if DesktopPath(`XDG_DESKTOP_DIR="$HOME/Desktop"`, d) != filepath.Join(d, "Desktop") {
		t.Fatal("desktop path")
	}
}
