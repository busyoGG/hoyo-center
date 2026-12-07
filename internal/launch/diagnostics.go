package launch

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// StageEvent contains no commands, environment or output. Best-effort diagnostics
// must never change the result of a launch stage.
type StageEvent struct {
	Stage  string
	Status string
	At     int64
	Code   *int
}

func stageEvent(dir, stage, status string, code *int) {
	if !diagnosticStage(stage) {
		return
	}
	_ = privateJSON(filepath.Join(dir, "stage-"+stage+"-"+status+".json"), StageEvent{stage, status, time.Now().UnixMilli(), code})
}
func diagnosticStage(stage string) bool {
	return stage == "prepare" || stage == "pre" || stage == "dpi" || stage == "game" || stage == "post"
}

type DiagnosticStage struct {
	Key, Name, Status, Advice string
	Started, Ended            int64
	Code                      *int
}
type Diagnostic struct {
	Session                                                             Session
	Stages                                                              []DiagnosticStage
	Runner, Tool, Wine, Prefix, Executable, RequestedAPI, LibraryStatus string
	Arguments                                                           []string
	Libraries                                                           []string
	EnvironmentNames                                                    []string
}

func (m *Manager) Diagnostics(game, id string) (*Diagnostic, error) {
	if err := validGame(game); err != nil {
		return nil, err
	}
	all, err := m.Sessions()
	if err != nil {
		return nil, err
	}
	var selected *Session
	for i := range all {
		if all[i].Game == game && (id == "" || all[i].ID == id) {
			s := all[i]
			selected = &s
		}
	}
	if selected == nil {
		return nil, nil
	}
	dir := filepath.Join(m.sessionRoot(), selected.ID)
	// IDs are local directory identifiers, never accept arbitrary paths from callers.
	if filepath.Base(selected.ID) != selected.ID || selected.ID == "." || selected.ID == ".." {
		return nil, fmt.Errorf("invalid session identifier")
	}
	var snap Snapshot
	if err = readJSON(filepath.Join(dir, "snapshot.json"), &snap); err != nil {
		return nil, err
	}
	d := &Diagnostic{Session: *selected, Runner: string(snap.Profile.Method.Runner), Tool: snap.Profile.Method.Tool, Prefix: snap.Profile.Method.Prefix, Executable: snap.Profile.Method.Executable, Arguments: append([]string(nil), snap.Profile.Method.Arguments...), RequestedAPI: "未指定（不能据此判断实际 API）", LibraryStatus: "未挂载；命中状态未知"}
	d.Wine = snap.Command.Environment["WINE"]
	for _, arg := range d.Arguments {
		if arg == "-use-d3d12" || arg == "-force-d3d12" {
			d.RequestedAPI = "DX12（启动参数，非运行证据）"
		}
		if arg == "-force-d3d11" {
			d.RequestedAPI = "DX11（启动参数，非运行证据）"
		}
	}
	for k := range snap.Command.Environment {
		d.EnvironmentNames = append(d.EnvironmentNames, k)
	}
	sort.Strings(d.EnvironmentNames)
	if paths := snap.Command.Environment["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"]; paths != "" {
		d.Libraries = strings.Split(paths, ":")
		d.LibraryStatus = "已配置只读库挂载；实际命中未知"
	}
	for _, row := range []struct {
		key, name string
		cmd       *Command
	}{{"prepare", "准备", &snap.Command}, {"pre", "前置脚本", snap.Pre}, {"dpi", "DPI 设置", snap.DPISetup}, {"game", "游戏进程", &snap.Command}, {"post", "退出脚本", snap.Post}} {
		stage := DiagnosticStage{Key: row.key, Name: row.name, Status: "未知"}
		if row.cmd == nil {
			stage.Status = "跳过"
		}
		var event StageEvent
		if readJSON(filepath.Join(dir, "stage-"+row.key+"-started.json"), &event) == nil {
			stage.Started = event.At
			stage.Status = "运行中"
		}
		if readJSON(filepath.Join(dir, "stage-"+row.key+"-finished.json"), &event) == nil {
			stage.Ended = event.At
			stage.Code = event.Code
			if event.Code != nil && *event.Code == 0 {
				stage.Status = "成功"
			} else {
				stage.Status = "失败"
			}
		}
		var code int
		if stage.Code == nil && readJSON(filepath.Join(dir, row.key+"-exit.json"), &code) == nil {
			stage.Code = &code
			stage.Status = "成功"
			if code != 0 {
				stage.Status = "失败"
			}
		}
		if row.key == "game" && stage.Code == nil && selected.ExitCode != nil {
			stage.Code = selected.ExitCode
			stage.Status = "成功"
			if *stage.Code != 0 {
				stage.Status = "失败"
			}
		}
		if row.key == "game" && stage.Started == 0 && selected.State == Running {
			stage.Status = "运行中"
		}
		if stage.Status == "运行中" && !selected.State.Active() {
			stage.Status = "未知（阶段未完整结束）"
		}
		if stage.Status == "失败" {
			stage.Advice = "查看本阶段日志；没有足够证据判断根因"
			if row.key == "pre" {
				stage.Advice = "前置脚本返回非零退出码，请检查脚本；未自动重跑"
			}
			if row.key == "dpi" {
				stage.Advice = "DPI 设置失败，请检查兼容层工具与 Prefix"
			}
			if row.key == "post" {
				stage.Advice = "退出脚本失败，不代表游戏未成功运行"
			}
		}
		d.Stages = append(d.Stages, stage)
	}
	return d, nil
}
func (m *Manager) DiagnosticLog(game, id, stage string) (string, error) {
	if !diagnosticStage(stage) || stage == "prepare" {
		return "", nil
	}
	d, err := m.Diagnostics(game, id)
	if err != nil || d == nil {
		return "", err
	}
	dir := filepath.Join(m.sessionRoot(), d.Session.ID)
	var out strings.Builder
	for _, suffix := range []string{".log.1", ".log"} {
		f, e := os.Open(filepath.Join(dir, stage+suffix))
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return "", e
		}
		info, e := f.Stat()
		if e != nil {
			f.Close()
			return "", e
		}
		_, e = f.Seek(max(0, info.Size()-64*1024), io.SeekStart)
		if e == nil {
			b, _ := io.ReadAll(io.LimitReader(f, 64*1024))
			out.Write(b)
		}
		f.Close()
	}
	return strings.ToValidUTF8(out.String(), "�"), nil
}

// DiagnosticExport is deliberately independent from Session/Snapshot: adding
// fields to either must not silently put arbitrary text or secrets in exports.
type DiagnosticExport struct {
	Version                 int
	Game                    string
	State                   State
	Created                 int64
	Stages                  []DiagnosticStage
	Runner                  string
	RequestedAPI, Libraries string
}

func (d *Diagnostic) ExportSummary() DiagnosticExport {
	api := "unspecified"
	if strings.HasPrefix(d.RequestedAPI, "DX11") {
		api = "DX11 requested"
	}
	if strings.HasPrefix(d.RequestedAPI, "DX12") {
		api = "DX12 requested"
	}
	runner := "unknown"
	if d.Runner == "wine" || d.Runner == "proton" {
		runner = d.Runner
	}
	stages := append([]DiagnosticStage(nil), d.Stages...)
	return DiagnosticExport{1, d.Session.Game, d.Session.State, d.Session.Created, stages, runner, api, fmt.Sprintf("configured=%t; hits=unknown", len(d.Libraries) > 0)}
}
func (d *Diagnostic) Export(w io.Writer) error {
	z := zip.NewWriter(w)
	f, err := z.Create("diagnostic.json")
	if err == nil {
		err = json.NewEncoder(f).Encode(d.ExportSummary())
	}
	closeErr := z.Close()
	if err != nil {
		return err
	}
	return closeErr
}
