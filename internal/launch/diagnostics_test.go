package launch

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagnosticEventsAndExport(t *testing.T) {
	m, _ := testManager(t)
	dir := filepath.Join(m.sessionRoot(), "demo")
	s := Session{ID: "demo", Game: "nap", State: Exited, Created: now(), ProfileName: "secret-uid"}
	cmd := Command{Argv: []string{os.Args[0], "-test.run=^TestControlledPayload$"}, Cwd: m.Root, Environment: map[string]string{"HOYO_LAUNCH_CONTROLLED_PAYLOAD": "1", "MY_SECRET": "secret-token", "MESA_DISK_CACHE_READ_ONLY_FOZ_DBS": "/private/library"}}
	snap := Snapshot{Profile: Profile{Method: Method{Kind: "compatibility", Compatibility: Compatibility{Runner: Proton, Prefix: "/private/user", Arguments: []string{"-force-d3d11", "secret-argument"}}}}, Command: cmd}
	if err := privateJSON(filepath.Join(dir, "snapshot.json"), snap); err != nil {
		t.Fatal(err)
	}
	_ = privateJSON(filepath.Join(dir, "session.json"), s)
	if code, err := ExecPart(dir, "game"); err != nil || code != 0 {
		t.Fatal(code, err)
	}
	d, err := m.Diagnostics("nap", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.RequestedAPI, "DX11") || len(d.Libraries) != 1 {
		t.Fatal(d)
	}
	if d.Stages[3].Status != "成功" || d.Stages[3].Started == 0 || d.Stages[1].Status != "跳过" {
		t.Fatal(d.Stages)
	}
	var b bytes.Buffer
	if err = d.Export(&b); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		r, _ := f.Open()
		raw, _ := io.ReadAll(r)
		r.Close()
		for _, secret := range []string{"secret-token", "secret-uid", "secret-argument", "/private/", "HOYO_LAUNCH_CONTROLLED_PAYLOAD"} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Fatal("export leaked secret")
			}
		}
	}
	log, err := m.DiagnosticLog("nap", "demo", "game")
	if err != nil || !strings.Contains(log, "controlled stdout") {
		t.Fatal(log, err)
	}
	snap.Command.Argv = []string{"/does-not-exist"}
	_ = privateJSON(filepath.Join(dir, "snapshot.json"), snap)
	if _, err = ExecPart(dir, "game"); err == nil {
		t.Fatal("missing executable accepted")
	}
	d, err = m.Diagnostics("nap", "demo")
	if err != nil || d.Stages[3].Status != "失败" {
		t.Fatal(d, err)
	}
}
func TestDiagnosticLegacyAndMissing(t *testing.T) {
	m, _ := testManager(t)
	dir := filepath.Join(m.sessionRoot(), "old")
	_ = privateJSON(filepath.Join(dir, "snapshot.json"), Snapshot{Profile: Profile{Method: Method{Kind: "script"}}})
	_ = privateJSON(filepath.Join(dir, "session.json"), Session{ID: "old", Game: "hk4e", State: Failed, Created: now()})
	d, err := m.Diagnostics("hk4e", "")
	if err != nil || d.Stages[0].Status != "未知" {
		t.Fatal(d, err)
	}
	if d, err = m.Diagnostics("hk4e", "missing"); err != nil || d != nil {
		t.Fatal(d, err)
	}
}
