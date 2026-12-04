package launch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func putFile(t *testing.T, p, contents string, mode os.FileMode) string {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(contents), mode); e != nil {
		t.Fatal(e)
	}
	return p
}
func testManager(t *testing.T) (*Manager, *fakeSystem) {
	t.Helper()
	d := t.TempDir()
	m, e := NewWithPaths(d, Paths{Profiles: filepath.Join(d, "config/launch.json"), State: filepath.Join(d, "state"), Executable: os.Args[0]})
	if e != nil {
		t.Fatal(e)
	}
	f := &fakeSystem{aliveMap: map[string]bool{}, codes: map[string]int{}}
	m.system = f
	return m, f
}
func TestProfilesPreserveRustJSON(t *testing.T) {
	m, _ := testManager(t)
	p := ScriptProfile("nap")
	p.Method.Script = "/not/executed"
	if e := m.SaveProfile(p); e != nil {
		t.Fatal(e)
	}
	q := p
	q.ID = newID()
	q.Name = "第二方案"
	q.Method = Method{Kind: "compatibility", Compatibility: NewCompatibility()}
	if e := m.SaveProfile(q); e != nil {
		t.Fatal(e)
	}
	if e := m.SetDefault("nap", q.ID); e != nil {
		t.Fatal(e)
	}
	store, e := LoadProfiles(m.paths.Profiles)
	if e != nil {
		t.Fatal(e)
	}
	if len(store.ForGame("nap")) != 2 || store.DefaultFor("nap").ID != q.ID {
		t.Fatal(store)
	}
	b, _ := os.ReadFile(m.paths.Profiles)
	var raw map[string]any
	if e = json.Unmarshal(b, &raw); e != nil {
		t.Fatal(e)
	}
	profiles := raw["profiles"].([]any)
	method := profiles[1].(map[string]any)["method"].(map[string]any)
	if method["kind"] != "compatibility" || method["runner"] != "wine" || method["wait_for_pre"] != true {
		t.Fatal(method)
	}
	if _, ok := method["Compatibility"]; ok {
		t.Fatal("non-Rust nested representation")
	}
	script := profiles[0].(map[string]any)["method"].(map[string]any)
	if len(script) != 2 {
		t.Fatal(script)
	}
	for _, p := range []string{m.paths.Profiles} {
		s, _ := os.Stat(p)
		if s.Mode().Perm() != 0600 {
			t.Fatal(s.Mode())
		}
	}
	if e = m.DeleteProfile(q.ID); e != nil {
		t.Fatal(e)
	}
	d, _ := m.DefaultProfile("nap")
	if d.ID != p.ID {
		t.Fatal(d)
	}
	unlock, e := m.reserve("nap")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = m.reserve("nap"); e == nil {
		t.Fatal("duplicate reservation")
	}
	unlock()
}
func TestSnapshotParityAndNoExecution(t *testing.T) {
	d := t.TempDir()
	wine := putFile(t, filepath.Join(d, "bin/wine"), "#!/bin/sh\nexit 97\n", 0755)
	exe := putFile(t, filepath.Join(d, "StarRail.exe"), "not executable", 0600)
	hook := putFile(t, filepath.Join(d, "hook"), "#!/bin/sh\nexit 98\n", 0755)
	cfg := putFile(t, filepath.Join(d, "MangoHud.conf"), "fps", 0600)
	putFile(t, filepath.Join(d, "bin/mangohud"), "#!/bin/sh\nexit 99\n", 0755)
	t.Setenv("PATH", filepath.Join(d, "bin"))
	t.Setenv("MANGOHUD_CONFIG", "inherited")
	dpi := uint32(144)
	c := NewCompatibility()
	c.Tool = wine
	c.Executable = exe
	c.Prefix = filepath.Join(d, "missing-prefix")
	c.Mangohud = true
	c.MangohudConfig = cfg
	c.DPI = &dpi
	c.Arguments = []string{"space arg", "; not shell"}
	c.PreScript = &hook
	c.PostScript = &hook
	p := Profile{newID(), "hkrpg", "Wine", Method{Kind: "compatibility", Compatibility: c}}
	s, e := BuildSnapshot(p)
	if e != nil {
		t.Fatal(e)
	}
	if s.Command.Argv[1] != wine || s.Command.Argv[2] != exe || s.Command.Argv[3] != "space arg" {
		t.Fatal(s.Command)
	}
	if _, ok := s.Command.Environment["MANGOHUD_CONFIG"]; ok {
		t.Fatal("inline MangoHud wins")
	}
	if s.Command.Environment["MANGOHUD_CONFIGFILE"] != cfg || s.DPISetup.Argv[1] != "reg.exe" || s.Pre == nil || !s.WaitForPre {
		t.Fatal(s)
	}
	if exists(c.Prefix) {
		t.Fatal("builder mutated Prefix")
	}
	p.Method.Environment["WINEPREFIX"] = "override"
	if _, e = BuildSnapshot(p); e == nil {
		t.Fatal("accepted reserved environment")
	}
	delete(p.Method.Environment, "WINEPREFIX")
	proton := filepath.Join(d, "Proton")
	putFile(t, filepath.Join(proton, "proton"), "not run", 0600)
	umu := putFile(t, filepath.Join(d, "bin/umu-run"), "#!/bin/sh\nexit 99\n", 0755)
	p.Method.Runner = Proton
	p.Method.Tool = proton
	p.Method.Umu = umu
	s, e = BuildSnapshot(p)
	if e != nil {
		t.Fatal(e)
	}
	if s.Command.Argv[0] != umu || s.Command.Environment["PROTONPATH"] != proton || s.Command.Environment["GAMEID"] != "umu-default" || s.DPISetup.Argv[0] != umu {
		t.Fatal(s)
	}
	bad := putFile(t, filepath.Join(d, "bad"), "no shebang", 0755)
	if _, e = ScriptCommand(bad); e == nil {
		t.Fatal("accepted no shebang")
	}
}
func TestDiscoveryAndLutrisReadOnlyPreview(t *testing.T) {
	d := t.TempDir()
	steam := filepath.Join(d, "Steam")
	library := filepath.Join(d, "Other Library")
	putFile(t, filepath.Join(steam, "steamapps/libraryfolders.vdf"), fmt.Sprintf(`"libraryfolders" { "0" { "path" %q "apps" { "123" "456" } } "1" "/legacy" }`, library), 0600)
	putFile(t, filepath.Join(library, "steamapps/common/Proton/proton"), "not run", 0600)
	wine := putFile(t, filepath.Join(d, "wine"), "#!/bin/sh\nexit 99\n", 0755)
	tools := DiscoverAt([]string{steam, steam}, nil, wine)
	if len(tools) != 2 || tools[0].Name != "系统 Wine" || tools[1].Runner != Proton {
		t.Fatal(tools)
	}
	if p := LibraryPaths(`// comment
"libraryfolders" { "0" { "path" "/a" "apps" { "123" "444" } } "1" "/b" }`); !reflect.DeepEqual(p, []string{"/a", "/b"}) {
		t.Fatal(p)
	}
	runtime := filepath.Join(d, "runtime")
	umu := putFile(t, filepath.Join(runtime, "umu-run"), "#!/bin/sh\nexit 99\n", 0755)
	if UmuAt("", []string{runtime}) != umu || UmuAt(wine, []string{runtime}) != wine {
		t.Fatal("umu priority")
	}
	root := filepath.Join(d, "lutris")
	exe := putFile(t, filepath.Join(d, "StarRail.exe"), "not run", 0600)
	putFile(t, filepath.Join(root, "system.yml"), "system:\n  env:\n    INHERITED: yes\n  prelaunch_wait: true\n  unknown: 3\n", 0600)
	putFile(t, filepath.Join(root, "runners/wine.yml"), "wine:\n  version: system\n  dpi: '144'\n  overrides:\n    dxgi: n,b\n", 0600)
	yaml := fmt.Sprintf("game:\n  exe: %q\n  prefix: %q\n  args: '--flag \"space value\"'\nsystem:\n  env:\n    NUMBER: 42\n  prelaunch_wait: false\n", exe, filepath.Join(d, "prefix"))
	file := putFile(t, filepath.Join(root, "games/hsr-123.yml"), yaml, 0600)
	db, e := openDB(filepath.Join(root, "pga.db"), false)
	if e != nil {
		t.Fatal(e)
	}
	for _, sql := range []string{`CREATE TABLE games(name TEXT,configpath TEXT,runner TEXT)`, `INSERT INTO games VALUES('DB display','hsr-123','wine')`, `INSERT INTO games VALUES('Missing','lost','wine')`, `INSERT INTO games VALUES('No YAML','','wine')`} {
		if e = db.exec(sql); e != nil {
			t.Fatal(e)
		}
	}
	db.close()
	before, _ := os.ReadFile(filepath.Join(root, "pga.db"))
	entries := DiscoverLutrisAt([]string{root, root})
	if len(entries) != 3 {
		t.Fatal(entries)
	}
	for _, entry := range entries {
		if entry.Name == "DB display" && entry.Error != nil {
			t.Fatal(entry)
		}
	}
	preview, e := ImportLutrisWithTools(file, "hkrpg", tools, "")
	if e != nil {
		t.Fatal(e)
	}
	c := preview.Profile.Method.Compatibility
	if c.WaitForPre || c.Environment["INHERITED"] != "yes" || c.Environment["NUMBER"] != "42" || c.DPI == nil || *c.DPI != 144 || len(c.Arguments) != 2 || len(preview.Missing) != 0 {
		t.Fatal(preview, c)
	}
	if !strings.Contains(strings.Join(preview.Unsupported, ","), "system.unknown") {
		t.Fatal(preview.Unsupported)
	}
	after, _ := os.ReadFile(filepath.Join(root, "pga.db"))
	if string(before) != string(after) {
		t.Fatal("modified Lutris DB")
	}
	contents, _ := os.ReadFile(file)
	if string(contents) != yaml || exists(c.Prefix) {
		t.Fatal("import mutated files")
	}
	if a, e := SplitWords(`one "two three" '' four\ five`); e != nil || !reflect.DeepEqual(a, []string{"one", "two three", "", "four five"}) {
		t.Fatal(a, e)
	}
}

type fakeSystem struct {
	aliveMap                map[string]bool
	codes                   map[string]int
	starts, kills, releases []string
	onStart                 func(string, []string)
	onAlive                 func(string)
	startErr                string
}

func (f *fakeSystem) available() error { return nil }
func (f *fakeSystem) start(u string, a []string, g bool) error {
	f.starts = append(f.starts, u)
	if strings.Contains(u, f.startErr) && f.startErr != "" {
		return fmt.Errorf("controlled start failure")
	}
	if f.onStart != nil {
		f.onStart(u, a)
	}
	return nil
}
func (f *fakeSystem) alive(u string) (bool, error) {
	if f.onAlive != nil {
		f.onAlive(u)
	}
	return f.aliveMap[u], nil
}
func (f *fakeSystem) status(u string) (int, error) { return f.codes[u], nil }
func (f *fakeSystem) kill(u string) error {
	f.kills = append(f.kills, u)
	f.aliveMap[u] = false
	return nil
}
func (f *fakeSystem) release(u string) { f.releases = append(f.releases, u) }
func TestManagedSessionsAndRecovery(t *testing.T) {
	for _, scenario := range []string{"normal", "pre-failed", "forced", "external", "nonwait-pre-failed", "cleanup-cancel", "start-failed"} {
		t.Run(scenario, func(t *testing.T) {
			m, f := testManager(t)
			d := m.Root
			hook := putFile(t, filepath.Join(d, "hook"), "#!/bin/sh\nexit 99\n", 0755)
			wine := putFile(t, filepath.Join(d, "wine"), "#!/bin/sh\nexit 99\n", 0755)
			exe := putFile(t, filepath.Join(d, "ZenlessZoneZero.exe"), "not run", 0600)
			c := NewCompatibility()
			c.Tool = wine
			c.Executable = exe
			c.Prefix = filepath.Join(d, "prefix")
			c.PreScript = &hook
			c.PostScript = &hook
			if scenario == "nonwait-pre-failed" {
				c.WaitForPre = false
			}
			p := Profile{newID(), "nap", "Session", Method{Kind: "compatibility", Compatibility: c}}
			if scenario == "external" {
				p.Method = Method{Kind: "script", Script: hook}
			}
			if e := m.SaveProfile(p); e != nil {
				t.Fatal(e)
			}
			s, e := m.Start("nap", "")
			if e != nil {
				t.Fatal(e)
			}
			if _, e = m.Start("nap", ""); e == nil {
				t.Fatal("duplicate start")
			}
			dir := filepath.Join(m.sessionRoot(), s.ID)
			if scenario == "start-failed" {
				f.startErr = "-game."
			}
			f.onStart = func(u string, a []string) {
				part := a[len(a)-1]
				switch part {
				case "pre":
					if scenario == "pre-failed" || scenario == "nonwait-pre-failed" {
						f.codes[u] = 7
					}
					_ = privateJSON(filepath.Join(dir, "pre-exit.json"), f.codes[u])
				case "game":
					_ = privateJSON(filepath.Join(dir, "game-started.json"), clockStamp())
					if scenario == "forced" || scenario == "nonwait-pre-failed" {
						f.aliveMap[u] = true
					}
				case "post":
					if scenario == "cleanup-cancel" {
						_ = marker(dir, "cleanup-stopped", "1")
					}
				}
			}
			checks := 0
			f.onAlive = func(u string) {
				if u == s.GameUnit && f.aliveMap[u] {
					checks++
					if scenario == "forced" {
						if e := m.Stop("nap"); e != nil {
							t.Fatal(e)
						}
					} else if checks > 1 {
						f.aliveMap[u] = false
					}
				}
			}
			// Stop invokes alive in the real backend, but the controlled fake kill is direct.
			if e = controlWith(dir, os.Args[0], f, nil); e != nil {
				t.Fatal(e)
			}
			latest, e := m.Status("nap")
			if e != nil {
				t.Fatal(e)
			}
			expected := Exited
			if scenario == "pre-failed" || scenario == "start-failed" {
				expected = Failed
			}
			if scenario == "external" {
				expected = Unknown
			}
			if latest.State != expected {
				t.Fatal(latest)
			}
			if scenario == "forced" && (latest.ExitReason == nil || *latest.ExitReason != "forced") {
				t.Fatal(latest)
			}
			if scenario == "cleanup-cancel" && !strings.Contains(latest.Message, "清理未完成") {
				t.Fatal(latest)
			}
			if scenario == "pre-failed" {
				for _, u := range f.starts[1:] {
					if u == s.GameUnit {
						t.Fatal("game ran after failed pre")
					}
				}
			}
			if expected == Unknown {
				if e = m.AcknowledgeUnknown("nap"); e != nil {
					t.Fatal(e)
				}
			}
			if exists(c.Prefix) {
				t.Fatal("executed actual prefix command")
			}
		})
	}
	m, f := testManager(t)
	s := Session{ID: newID(), Game: "nap", State: Running, Created: now() - 20000, ControlUnit: "controlled-control", GameUnit: "controlled-game", PreUnit: "controlled-pre", PostUnit: "controlled-post"}
	p := filepath.Join(m.sessionRoot(), s.ID, "session.json")
	if e := privateJSON(p, s); e != nil {
		t.Fatal(e)
	}
	status, e := m.Status("nap")
	if e != nil || status.State != Unknown {
		t.Fatal(status, e)
	}
	f.aliveMap[s.GameUnit] = true
	if e = m.AcknowledgeUnknown("nap"); e == nil {
		t.Fatal("ack while running")
	}
	if e = m.Stop("nap"); e != nil {
		t.Fatal(e)
	}
	if e = m.AcknowledgeUnknown("nap"); e != nil {
		t.Fatal(e)
	}
}

func TestPlaytimePersistenceSuspendAndDST(t *testing.T) {
	d := t.TempDir()
	h := History{filepath.Join(d, "history.db")}
	s := Session{ID: "record", Game: "nap", ProfileName: "test"}
	start := Stamp{1735689600000, 100, 100}
	if e := h.start(s, start, false); e != nil {
		t.Fatal(e)
	}
	end := Stamp{start.UTC + 90000, 90100, 90100}
	for range 2 {
		if e := h.append(s.ID, start, end, false); e != nil {
			t.Fatal(e)
		}
	}
	if e := h.finish(s.ID, "normal", false); e != nil {
		t.Fatal(e)
	}
	out, e := (History{h.Path}).Summary("nap")
	if e != nil || out.TotalMS != 90000 {
		t.Fatal(out, e)
	}
	orphan := s
	orphan.ID = "orphan"
	if e = h.start(orphan, start, true); e != nil {
		t.Fatal(e)
	}
	if e = h.append(orphan.ID, start, Stamp{start.UTC + 30000, 30100, 30100}, true); e != nil {
		t.Fatal(e)
	}
	db, e := h.connect()
	if e != nil {
		t.Fatal(e)
	}
	e = db.exec(`UPDATE sessions SET identity='missing' WHERE id='orphan'`)
	db.close()
	if e != nil {
		t.Fatal(e)
	}
	out, e = h.Summary("nap")
	if e != nil || out.TotalMS != 120000 {
		t.Fatal(out, e)
	}
	for _, r := range out.Records {
		if r.ID == "orphan" && (r.Active || !r.Partial || r.Status != "incomplete") {
			t.Fatal(r)
		}
	}
	sessionDir := filepath.Join(d, "session")
	if e = privateDir(sessionDir); e != nil {
		t.Fatal(e)
	}
	r := newRecording(Session{ID: "sleep", Game: "nap"}, Snapshot{Profile: Profile{Method: Method{Kind: "script"}}}, sessionDir)
	r.history = History{filepath.Join(d, "sleep.db")}
	r.tick(sessionDir, true, start)
	if r.checkpoint != nil {
		t.Fatal("counted pre")
	}
	_ = privateJSON(filepath.Join(sessionDir, "game-started.json"), start)
	before := Stamp{start.UTC + 10000, 10100, 10100}
	r.tick(sessionDir, true, before)
	r.suspend(sessionDir, true, before)
	wake := Stamp{before.UTC + 3600000, 10100, 3610100}
	r.suspend(sessionDir, false, wake)
	r.tick(sessionDir, true, Stamp{wake.UTC + 5000, 15100, wake.Boot + 5000})
	r.finish(sessionDir, "incomplete", true)
	r.tick(sessionDir, true, Stamp{wake.UTC + 300000, 315100, wake.Boot + 300000})
	out, e = r.history.Summary("nap")
	if e != nil || out.TotalMS != 15000 || !out.Records[0].Partial {
		t.Fatal(out, e)
	}
	sum := int64(0)
	for _, n := range out.Days {
		sum += n
	}
	if sum != out.TotalMS {
		t.Fatal(out)
	}
	loc, e := time.LoadLocation("America/New_York")
	if e != nil {
		t.Fatal(e)
	}
	a, _ := time.Parse(time.RFC3339, "2025-03-08T23:30:00-05:00")
	b, _ := time.Parse(time.RFC3339, "2025-03-10T00:30:00-04:00")
	segments := SplitLocal(a.UnixMilli(), b.UnixMilli(), b.Sub(a).Milliseconds(), loc)
	if len(segments) != 3 || segments[1].DurationMS != 23*3600000 {
		t.Fatal(segments)
	}
}
