package desktop

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// UI state belongs to the MyGo main thread. Managers and immutable work inputs
// may cross threads; no filesystem or service-manager calls run in a view.
var launchUIs = map[*App]*launchUIState{}
var launchGames = []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"}

type launchUIState struct {
	manager         *launch.Manager
	known           map[string]bool
	revision        map[string]uint64
	ready, polling  bool
	pending         map[string]bool
	sessions        map[string]*launch.Session
	profiles        map[string][]launch.Profile
	defaults        map[string]string
	errors          map[string]string
	message         map[string]string
	confirming      map[string]bool
	editors         map[string]*launchEditor
	shortcuts       map[string]*launchShortcutDialog
	shortcutOpening map[string]bool
	logs            map[string]*launchLog
	calendars       map[string]*playtimeCalendar
	playtimeGame    string
	theme           ui.Theme
	done            chan struct{}
}

func newLaunchUIState() *launchUIState {
	return &launchUIState{known: map[string]bool{}, revision: map[string]uint64{}, pending: map[string]bool{}, sessions: map[string]*launch.Session{}, profiles: map[string][]launch.Profile{}, defaults: map[string]string{}, errors: map[string]string{}, message: map[string]string{}, confirming: map[string]bool{}, editors: map[string]*launchEditor{}, shortcuts: map[string]*launchShortcutDialog{}, shortcutOpening: map[string]bool{}, logs: map[string]*launchLog{}, calendars: map[string]*playtimeCalendar{}, theme: *ui.DarkTheme(), done: make(chan struct{})}
}

func (a *App) initLaunch() {
	if launchUIs[a] != nil {
		return
	}
	s := newLaunchUIState()
	launchUIs[a] = s
	root := a.Root
	mygo.App.OnQuit(func() { close(s.done); delete(launchUIs, a) })
	go func() {
		m, err := launch.New(root)
		if err == nil {
			err = shader.ConfigureManager(m)
		}
		a.Update(func() {
			if launchUIs[a] != s {
				return
			}
			if err != nil {
				s.message[""] = err.Error()
				return
			}
			s.manager = m
			a.pollLaunch()
		})
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-s.done:
				return
			case <-ticker.C:
				mygo.RunOnMain(func() {
					if launchUIs[a] == s {
						a.pollLaunch()
					}
				})
			}
		}
	}()
}

func (a *App) pollLaunch() {
	s := launchUIs[a]
	if s == nil || s.manager == nil || s.polling || a.maintenance || a.restartRequired {
		return
	}
	s.polling = true
	m := s.manager
	revisions := map[string]uint64{}
	for _, code := range launchGames {
		revisions[code] = s.revision[code]
	}
	go func() {
		available := launch.Available()

		results := map[string]launchPollResult{}
		for _, code := range launchGames {
			r := launchPollResult{}
			r.session, r.err = m.Status(code)
			if r.err == nil {
				r.profiles, r.err = m.Profiles(code)
			}
			if r.err == nil {
				var p *launch.Profile
				p, r.err = m.DefaultProfile(code)
				if p != nil {
					r.def = p.ID
				}
			}
			r.summary, r.historyErr = m.Playtime(code)
			results[code] = r
		}
		mygo.RunOnMain(func() {
			if launchUIs[a] != s {
				return
			}
			s.polling = false
			if s.applyPoll(revisions, available, results) && a.Window != nil {
				a.Window.Invalidate()
			}
		})
	}()
}

type launchPollResult struct {
	session    *launch.Session
	profiles   []launch.Profile
	def        string
	err        error
	summary    launch.Summary
	historyErr error
}

// applyPoll runs on the UI thread. Polling alone must not rebuild the view.
func (s *launchUIState) applyPoll(revisions map[string]uint64, available error, results map[string]launchPollResult) bool {
	changed := s.ready != (available == nil)
	s.ready = available == nil
	message := ""
	if available != nil {
		message = "启动服务不可用：" + available.Error()
	}
	changed = changed || s.message[""] != message
	s.message[""] = message
	for code, r := range results {
		if s.revision[code] != revisions[code] || s.pending[code] {
			continue
		}
		errorText := ""
		if r.err != nil {
			errorText = r.err.Error()
		}
		gameChanged := s.errors[code] != errorText
		if r.err != nil {
			s.errors[code] = errorText
		} else {
			gameChanged = gameChanged || !s.known[code] ||
				!reflect.DeepEqual(s.sessions[code], r.session) ||
				!reflect.DeepEqual(s.profiles[code], r.profiles) || s.defaults[code] != r.def
			delete(s.errors, code)
			s.known[code] = true
			s.sessions[code], s.profiles[code], s.defaults[code] = r.session, r.profiles, r.def
		}
		p := s.calendar(code)
		historyError := ""
		if r.historyErr != nil {
			historyError = r.historyErr.Error()
		}
		changed = changed || gameChanged || p.err != historyError
		p.err = historyError
		if r.historyErr == nil {
			changed = changed || !reflect.DeepEqual(p.summary, r.summary)
			p.summary = r.summary
		}
		if e := s.editors[code]; e != nil && gameChanged {
			e.win.Invalidate()
		}
	}
	return changed
}

func (a *App) gameBlocked(code string) bool {
	s := launchUIs[a]
	if s == nil {
		return false
	}
	// Starting a session immediately reserves its game in the shell; don't wait
	// for the next service poll before blocking updates, repair and path changes.
	if !s.known[code] || s.errors[code] != "" {
		return true
	}
	if s.pending[code] {
		return true
	}
	session := s.sessions[code]
	return session != nil && (session.State.Active() || session.State == launch.Unknown)
}

func (a *App) launchAction(code, action string) {
	s := launchUIs[a]
	if s == nil || s.manager == nil || s.pending[code] {
		return
	}
	if action == "start" {
		if a.Busy(code) {
			s.message[code] = "正在操作游戏文件，请等待任务结束"
			return
		}
		if a.gameBlocked(code) || !s.ready || s.errors[code] != "" {
			return
		}
		if len(s.profiles[code]) == 0 {
			a.openLaunchEditor(code)
			return
		}
	}
	s.pending[code] = true
	s.revision[code]++
	s.confirming[code] = false
	s.message[code] = "正在提交…"
	m := s.manager
	id := s.defaults[code]
	go func() {
		var err error
		switch action {
		case "start":
			_, err = m.Start(code, id)
		case "stop":
			err = errors.Join(m.Stop(code), m.StopCleanup(code))
		case "ack":
			err = m.AcknowledgeUnknown(code)
		}
		session, statusErr := m.Status(code)
		a.Update(func() {
			if launchUIs[a] != s {
				return
			}
			s.pending[code] = false
			s.revision[code]++
			if statusErr == nil {
				s.sessions[code] = session
				delete(s.errors, code)
				s.known[code] = true
			} else {
				s.errors[code] = statusErr.Error()
			}
			if err != nil {
				s.message[code] = err.Error()
			} else if statusErr != nil {
				s.message[code] = statusErr.Error()
			} else {
				s.message[code] = ""
			}
			a.pollLaunch()
		})
	}()
}

func (a *App) renderLaunch(c *ui.Context, code string) {
	s := launchUIs[a]
	if s == nil {
		return
	}
	s.theme = *c.Theme()
	ui.Column(c).Key("launch-" + code).Gap(8).Children(func() {
		ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			label := "开始游戏"
			if len(s.profiles[code]) == 0 {
				label = "配置启动"
			}
			if session := s.sessions[code]; session != nil && (session.State.Active() || session.State == launch.Unknown) {
				label = "游戏运行中"
			} else if !s.known[code] {
				label = "正在检查会话"
			}
			if ui.PrimaryButton(c, "▶  "+label).Height(44).Radius(18).Disabled(!s.ready || s.pending[code] || a.gameBlocked(code) || s.errors[code] != "" || a.Busy(code)).Clicked() {
				a.launchAction(code, "start")
			}
			selected := s.defaults[code]
			launchProfileSelect(c, &selected, s.profiles[code], false)
			if selected != s.defaults[code] {
				a.setLaunchDefault(code, selected)
			}
			if featureButton(c, "创建快捷方式").Height(44).Padding(10, 12).Radius(18).Disabled(!s.ready || s.manager == nil || s.pending[code] || s.shortcutOpening[code] || a.maintenance || a.restartRequired).Clicked() {
				a.openLaunchShortcuts(code)
			}
			if launchIconButton(c, "settings", "启动设置").Clicked() {
				a.openLaunchEditor(code)
			}
			if launchIconButton(c, "diagnostic", "启动诊断").Clicked() {
				a.openDiagnostic(code)
			}
			if launchIconButton(c, "log", "启动日志").Clicked() {
				a.openLaunchLog(code)
			}
			if session := s.sessions[code]; session != nil && (session.State.Active() || session.State == launch.Unknown) {
				if ui.Button(c, "强制停止").Height(44).Radius(18).Disabled(s.pending[code]).Clicked() {
					s.confirming[code] = true
				}
			}
		})
		message := s.message[code]
		if message == "" {
			message = s.errors[code]
		}
		if message == "" {
			message = s.message[""]
		}
		if message == "" {
			if session := s.sessions[code]; session != nil {
				message = session.State.Label() + " · " + session.Message
			} else {
				message = "启动方案独立于游戏安装；首次使用请配置已有环境"
			}
		}
		ui.Text(c, message).FontSize(12).TextColor(c.Theme().TextMuted)
		if s.confirming[code] {
			ui.Column(c).Padding(12).Gap(8).Radius(18).Background(c.Theme().Surface).Children(func() {
				ui.Text(c, "确认强制停止整个受管会话？未保存进度可能丢失。将停止游戏、前置脚本与清理脚本；共享 Prefix 可能影响其他程序，外部委托进程可能无法停止。")
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c, "确认停止整个会话").Disabled(s.pending[code]).Clicked() {
						a.launchAction(code, "stop")
					}
					if ui.Button(c, "取消").Clicked() {
						s.confirming[code] = false
					}
				})
			})
		}
		if session := s.sessions[code]; session != nil && session.State == launch.Unknown {
			ui.Text(c, "状态未知：请先确认游戏和清理进程均已退出，再解除限制。")
			if ui.Button(c, "我已确认全部退出，解除限制").Disabled(s.pending[code]).Clicked() {
				a.launchAction(code, "ack")
			}
		}
	})
}

// Vector icons do not depend on the system font supplying symbol/emoji glyphs.
func launchIconButton(c *ui.Context, kind, label string) ui.Element {
	b := ui.ButtonBase(c.Key(kind)).Size(44, 44).Label(label)
	color, bg := c.Theme().Text, c.Theme().Surface
	if b.Hovered() {
		bg = c.Theme().SurfaceHover
	}
	if b.Pressed() {
		bg = c.Theme().SurfacePressed
	}
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillPath(SuperellipsePath(r, 18), bg)
		x, y := r.X+r.W/2, r.Y+r.H/2
		path := &ui.Path{}
		if kind == "settings" {
			path.Circle(x, y, 5)
			path.Circle(x, y, 1.8)
			for i := 0; i < 8; i++ {
				angle := float64(i) * math.Pi / 4
				co, si := float32(math.Cos(angle)), float32(math.Sin(angle))
				path.MoveTo(x+6*co, y+6*si).LineTo(x+8*co, y+8*si)
			}
		} else {
			path.MoveTo(x-6, y-8).LineTo(x+6, y-8).LineTo(x+6, y+8).LineTo(x-6, y+8).Close()
			for _, dy := range []float32{-3, 0, 3} {
				path.MoveTo(x-3, y+dy).LineTo(x+3, y+dy)
			}
		}
		p.StrokePath(path, 1.5, color)
	})
	return b
}

func launchProfileSelect(c *ui.Context, selected *string, profiles []launch.Profile, follow bool) bool {
	label := "选择启动方案"
	if follow && *selected == "" {
		label = "始终使用默认方案"
	}
	for _, p := range profiles {
		if p.ID == *selected {
			label = p.Name
		}
	}
	parts := ui.SelectBase(c, selected)
	parts.Trigger.Label(label).MinWidth(180).Height(44).Radius(18).Padding(10, 14).Background(c.Theme().Surface).Border(1, c.Theme().Border).Children(func() { ui.Text(c, label+"  ▾") })
	parts.Popup(func(panel ui.Element) {
		panel.Padding(8).Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(18).MaxHeight(280).Children(func() {
			desktopScroll(c, nil).MaxHeight(260).Children(func() {
				if follow {
					parts.Item("").Children(func() { ui.Text(c, "始终使用默认方案") })
				}
				if len(profiles) == 0 {
					ui.Text(c, "暂无方案，请打开启动设置")
				}
				for _, p := range profiles {
					parts.Item(p.ID).Padding(10).Radius(12).Children(func() { ui.Text(c, p.Name) })
				}
			})
		})
	})
	return parts.Trigger.Changed()
}

func (a *App) setLaunchDefault(code, id string) {
	s := launchUIs[a]
	if s.manager == nil || s.pending[code] {
		return
	}
	s.pending[code] = true
	s.revision[code]++
	m := s.manager
	go func() {
		err := m.SetDefault(code, id)
		a.Update(func() {
			s.pending[code] = false
			s.revision[code]++
			if err != nil {
				s.message[code] = err.Error()
			} else {
				s.defaults[code] = id
			}
			a.pollLaunch()
		})
	}()
}

func launchLogTail(text string) string {
	const size = 128 * 1024
	if len(text) <= size {
		return text
	}
	start := len(text) - size
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	lines := strings.SplitN(text, "\n", 6)
	header := strings.Join(lines[:min(5, len(lines))], "\n")
	return header + "\n（输出仅显示最近 128 KiB）\n" + text[start:]
}

type launchLog struct {
	win      *mygo.Window
	lastPoll time.Time
	pending  bool
	text     string
	follow   bool
	scroll   ui.ScrollState
}

func (a *App) openLaunchLog(code string) {
	s := launchUIs[a]
	if l := s.logs[code]; l != nil {
		l.win.Show()
		l.win.Focus()
		return
	}
	l := &launchLog{text: "正在读取启动日志…", follow: true}
	s.logs[code] = l
	l.win = mygo.NewWindow(mygo.WindowOptions{Title: "启动日志 · " + code + " · 原始输出可能包含敏感信息", Width: 840, Height: 640, Content: ui.View(func(c *ui.Context) {
		a.colors(c)
		c.After(500 * time.Millisecond)
		a.pollLaunchLog(code, l)
		ui.Column(c).Fill().Padding(20).Gap(12).Children(func() {
			if ui.Button(c, "复制原始日志（可能包含敏感信息）").Clicked() {
				c.WriteClipboard(l.text)
			}
			if ui.Checkbox(c, &l.follow, "实时更新 · 跟随最新输出").Changed() && l.follow {
				l.scroll.Y = math.MaxFloat32
			}
			desktopScroll(c, &l.scroll).Grow(1).MinHeight(0).Children(func() { ui.Text(c, l.text).Selectable().FontSize(13) })
		})
	})})
	l.win.OnClosed(func() {
		if s.logs[code] == l {
			delete(s.logs, code)
		}
	})
	l.win.Focus()
	a.pollLaunchLog(code, l)
}

func (a *App) pollLaunchLog(code string, l *launchLog) {
	s := launchUIs[a]
	if s == nil || s.manager == nil || l.pending || time.Since(l.lastPoll) < 500*time.Millisecond {
		return
	}
	l.pending = true
	l.lastPoll = time.Now()
	m := s.manager
	go func() {
		text, err := m.Logs(code)
		if err != nil {
			text = "暂时无法读取启动日志，正在重试。\n" + err.Error()
		}
		if text == "" {
			text = "尚无启动日志"
		}
		text = launchLogTail(text)
		a.Update(func() {
			if s.logs[code] != l {
				return
			}
			l.pending = false
			if l.text != text {
				l.text = text
				if l.follow {
					l.scroll.Y = math.MaxFloat32
				}
			}
			l.win.Invalidate()
		})
	}()
}

type launchEnvRow struct{ name, value string }
type launchEditor struct {
	app                                                       *App
	game                                                      string
	win                                                       *mygo.Window
	profile                                                   launch.Profile
	fields                                                    map[string]*string
	environment                                               []launchEnvRow
	compatibility, proton, advanced, wait, gamemode, mangohud bool
	pending, scanning, lutrisOpen                             bool
	tools                                                     []launch.Tool
	umu                                                       string
	message, warnings                                         string
	lutris                                                    []launch.LutrisEntry
	lutrisSelected                                            string
}

var launchFieldLabels = map[string]string{
	"name": "方案名称", "script": "可执行脚本（需要 #!；其他配置由脚本负责）", "tool": "Wine 可执行文件 / Proton 目录", "umu": "umu-run（留空自动检测系统与 Lutris）", "prefix": "Prefix 路径（可填写尚不存在的新路径）", "exe": "入口程序", "args": "参数（支持引号，不执行 Shell）", "cwd": "工作目录（留空为入口目录）", "wrapper": "命令包装器", "gamescope": "Gamescope 命令与参数（留空禁用）", "dpi": "DPI（48–768；留空保持原值；96 = 100%，144 = 150%）", "dll": "DLL 覆盖", "gameid": "umu GAMEID", "pre": "启动前脚本", "post": "结束后脚本", "mangohud_config": "MangoHud 配置文件（留空使用默认配置）",
}

func (e *launchEditor) load(p launch.Profile) {
	e.profile = p
	e.fields = map[string]*string{}
	for key := range launchFieldLabels {
		v := ""
		e.fields[key] = &v
	}
	e.environment = nil
	e.compatibility = p.Method.Kind == "compatibility"
	e.advanced = true
	e.proton = false
	e.wait = true
	e.gamemode = false
	e.mangohud = false
	e.set("name", p.Name)
	e.set("script", p.Method.Script)
	c := p.Method.Compatibility
	if e.compatibility {
		e.proton = c.Runner == launch.Proton
		e.wait = c.WaitForPre
		e.gamemode = c.Gamemode
		e.mangohud = c.Mangohud
		for key, value := range map[string]string{"tool": c.Tool, "umu": c.Umu, "prefix": c.Prefix, "exe": c.Executable, "cwd": c.WorkingDirectory, "args": joinLaunchWords(c.Arguments), "wrapper": joinLaunchWords(c.Wrapper), "gamescope": joinLaunchWords(c.Gamescope), "dll": c.DLLOverrides, "gameid": c.GameID, "mangohud_config": c.MangohudConfig} {
			e.set(key, value)
		}
		if c.DPI != nil {
			e.set("dpi", strconv.FormatUint(uint64(*c.DPI), 10))
		}
		if c.PreScript != nil {
			e.set("pre", *c.PreScript)
		}
		if c.PostScript != nil {
			e.set("post", *c.PostScript)
		}
		keys := []string{}
		for k := range c.Environment {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			e.environment = append(e.environment, launchEnvRow{k, c.Environment[k]})
		}
	} else {
		e.set("gameid", "umu-default")
	}
	e.fillUmu()
}
func (e *launchEditor) set(key, value string) {
	if p := e.fields[key]; p != nil {
		*p = value
	}
}
func (e *launchEditor) value(key string) string {
	if p := e.fields[key]; p != nil {
		return *p
	}
	return ""
}
func (e *launchEditor) fillUmu() {
	if e.proton && e.value("umu") == "" && e.umu != "" {
		e.set("umu", e.umu)
	}
}
func joinLaunchWords(words []string) string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = "'" + strings.ReplaceAll(w, "'", "'\\''") + "'"
	}
	return strings.Join(out, " ")
}

// Keep the API switch and editable arguments in sync without changing a profile
// merely by opening it. All unrelated arguments retain their order and values.
func (e *launchEditor) setDX12(enabled bool) error {
	args, err := launch.SplitWords(e.value("args"))
	if err != nil {
		return fmt.Errorf("参数：%w", err)
	}
	kept := make([]string, 0, len(args)+1)
	for _, arg := range args {
		switch arg {
		case "-use-d3d12", "-force-d3d12", "-force-d3d11", "-use-d3d11":
		default:
			kept = append(kept, arg)
		}
	}
	api := "-force-d3d11"
	if enabled {
		api = "-use-d3d12"
	}
	e.set("args", joinLaunchWords(append(kept, api)))
	return nil
}

func (e *launchEditor) renderGraphicsAPI(c *ui.Context) {
	args, err := launch.SplitWords(e.value("args"))
	dx12 := false
	for _, arg := range args {
		if arg == "-use-d3d12" || arg == "-force-d3d12" {
			dx12 = true
		}
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if ui.Switch(c, &dx12).Label("使用 DX12 启动").Disabled(err != nil).Changed() {
			if err := e.setDX12(dx12); err != nil {
				e.message = err.Error()
			}
		}
		ui.Text(c, "使用 DX12 启动")
	})
	ui.Text(c, "开启使用 -use-d3d12；关闭使用 -force-d3d11。保存方案后生效，不自动启动游戏。").FontSize(12)
}

func (e *launchEditor) draft() (launch.Profile, error) {
	p := e.profile
	p.Name = e.value("name")
	p.Game = e.game
	if strings.TrimSpace(p.Name) == "" {
		return p, fmt.Errorf("请填写方案名称")
	}
	if !e.compatibility {
		p.Method = launch.Method{Kind: "script", Script: e.value("script")}
		return p, nil
	}
	c := launch.NewCompatibility()
	c.Runner = launch.Wine
	if e.proton {
		c.Runner = launch.Proton
	}
	c.Tool = e.value("tool")
	c.Umu = e.value("umu")
	c.Prefix = e.value("prefix")
	c.Executable = e.value("exe")
	c.WorkingDirectory = e.value("cwd")
	c.DLLOverrides = e.value("dll")
	c.GameID = e.value("gameid")
	c.MangohudConfig = e.value("mangohud_config")
	var err error
	if c.Arguments, err = launch.SplitWords(e.value("args")); err != nil {
		return p, fmt.Errorf("参数：%w", err)
	}
	if c.Wrapper, err = launch.SplitWords(e.value("wrapper")); err != nil {
		return p, fmt.Errorf("包装器：%w", err)
	}
	if c.Gamescope, err = launch.SplitWords(e.value("gamescope")); err != nil {
		return p, fmt.Errorf("Gamescope：%w", err)
	}
	c.WaitForPre = e.wait
	c.Gamemode = e.gamemode
	c.Mangohud = e.mangohud
	if dpi := strings.TrimSpace(e.value("dpi")); dpi != "" {
		v, err := strconv.ParseUint(dpi, 10, 32)
		if err != nil || v < 48 || v > 768 {
			return p, fmt.Errorf("DPI 请输入 48–768 之间的整数")
		}
		v32 := uint32(v)
		c.DPI = &v32
	}
	for _, r := range e.environment {
		if r.name == "" {
			return p, fmt.Errorf("环境变量名不能为空，请填写或删除空行")
		}
		if strings.ContainsAny(r.name, "=\x00") || strings.ContainsRune(r.value, 0) {
			return p, fmt.Errorf("环境变量名不能含 =，名称和值不能含空字符")
		}
		if _, ok := c.Environment[r.name]; ok {
			return p, fmt.Errorf("环境变量名重复：%s", r.name)
		}
		c.Environment[r.name] = r.value
	}
	if v := e.value("pre"); v != "" {
		c.PreScript = &v
	}
	if v := e.value("post"); v != "" {
		c.PostScript = &v
	}
	p.Method = launch.Method{Kind: "compatibility", Compatibility: c}
	return p, nil
}

func (a *App) openLaunchEditor(code string) {
	s := launchUIs[a]
	if s.manager == nil {
		return
	}
	if e := s.editors[code]; e != nil {
		e.win.Show()
		e.win.Focus()
		return
	}
	e := &launchEditor{app: a, game: code}
	p := launch.ScriptProfile(code)
	for _, v := range s.profiles[code] {
		if v.ID == s.defaults[code] {
			p = v
			break
		}
	}
	e.load(p)
	s.editors[code] = e
	e.win = mygo.NewWindow(mygo.WindowOptions{Title: "启动设置 · " + code, Width: 800, Height: 820, Content: ui.View(e.view)})
	e.win.OnClosed(func() {
		if s.editors[code] == e {
			delete(s.editors, code)
		}
	})
	e.win.Focus()
	e.scan()
}
func (e *launchEditor) scan() {
	if e.scanning {
		return
	}
	e.scanning = true
	go func() {
		tools := launch.DiscoverTools()
		umu := launch.DiscoverUmu()
		entries := launch.DiscoverLutris()
		e.app.Update(func() {
			e.scanning = false
			e.tools = tools
			e.umu = umu
			e.lutris = entries
			e.fillUmu()
			e.win.Invalidate()
		})
	}()
}
func (e *launchEditor) work(fn func(*launch.Manager) error, done func()) {
	if e.pending {
		return
	}
	s := launchUIs[e.app]
	if s == nil || s.manager == nil {
		return
	}
	e.pending = true
	s.revision[e.game]++
	e.message = "正在处理…"
	m := s.manager
	go func() {
		err := fn(m)
		profiles, readErr := m.Profiles(e.game)
		def, _ := m.DefaultProfile(e.game)
		e.app.Update(func() {
			e.pending = false
			s.revision[e.game]++
			if err != nil {
				e.message = err.Error()
			} else {
				e.message = "操作完成，下次启动生效"
				if done != nil {
					done()
				}
			}
			if readErr == nil {
				s.profiles[e.game] = profiles
				if def != nil {
					s.defaults[e.game] = def.ID
				} else {
					delete(s.defaults, e.game)
				}
			}
			e.win.Invalidate()
			e.app.pollLaunch()
		})
	}()
}
func (e *launchEditor) save(closeWindow, setDefault bool) {
	p, err := e.draft()
	if err != nil {
		e.message = err.Error()
		return
	}
	e.work(func(m *launch.Manager) error {
		if _, err := launch.BuildSnapshot(p); err != nil {
			return err
		}
		if err := m.SaveProfile(p); err != nil {
			return err
		}
		if setDefault {
			return m.SetDefault(e.game, p.ID)
		}
		return nil
	}, func() {
		e.profile = p
		if closeWindow {
			e.win.Close()
		}
	})
}
func (e *launchEditor) pick(key string) {
	directory := key == "prefix" || key == "cwd" || (key == "tool" && e.proton)
	parent := e.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "选择启动配置路径", Directory: directory, CreateDirectories: true})
		e.app.Update(func() {
			if err != nil {
				e.message = err.Error()
			} else if len(paths) > 0 {
				e.set(key, paths[0])
			}
			e.win.Invalidate()
		})
	}()
}
func (e *launchEditor) row(c *ui.Context, key string) {
	ui.Column(c).Key(key).Gap(4).Children(func() {
		ui.Text(c, launchFieldLabels[key]).FontSize(13)
		ui.Row(c).Gap(8).Children(func() {
			ui.TextInput(c, e.fields[key]).Grow(1).MinWidth(0).Radius(14).Label(launchFieldLabels[key])
			switch key {
			case "script", "tool", "umu", "prefix", "exe", "cwd", "pre", "post", "mangohud_config":
				if ui.Button(c, "选择…").Radius(14).Clicked() {
					e.pick(key)
				}
			}
		})
	})
}
func (e *launchEditor) view(c *ui.Context) {
	s := launchUIs[e.app]
	if s == nil {
		return
	}
	e.app.colors(c)
	ui.Column(c).Fill().Padding(20).Children(func() {
		desktopScroll(c, nil).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Disabled(e.pending).Children(func() {
				ui.Text(c, "启动设置").FontSize(24)
				ui.Text(c, "方案独立于游戏安装；只使用已有工具，不会安装组件或修改 Lutris 原配置。").FontSize(12).TextColor(c.Theme().TextMuted)
				selected := e.profile.ID
				launchProfileSelect(c, &selected, s.profiles[e.game], false)
				if selected != e.profile.ID {
					for _, p := range s.profiles[e.game] {
						if p.ID == selected {
							e.warnings = ""
							e.load(p)
							break
						}
					}
				}
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if ui.Button(c, "新建").Clicked() {
						e.warnings = ""
						e.load(launch.ScriptProfile(e.game))
					}
					if ui.Button(c, "复制").Clicked() {
						p, err := e.draft()
						if err != nil {
							e.message = err.Error()
						} else {
							p.ID = launch.ScriptProfile(e.game).ID
							p.Name += " 副本"
							e.warnings = ""
							e.load(p)
						}
					}
					if ui.Button(c, "删除").Clicked() {
						id := e.profile.ID
						e.work(func(m *launch.Manager) error { return m.DeleteProfile(id) }, func() { e.warnings = ""; e.load(launch.ScriptProfile(e.game)) })
					}
					if ui.Button(c, "设为默认").Clicked() {
						e.save(false, true)
					}
					if ui.Button(c, "从 Lutris 导入…").Clicked() {
						e.lutrisOpen = !e.lutrisOpen
						if e.lutrisOpen {
							e.scan()
						}
					}
				})
				if e.lutrisOpen {
					e.renderLutris(c)
				}
				e.row(c, "name")
				method := "脚本启动"
				if e.compatibility {
					method = "兼容层启动"
				}
				if ui.Select(c, &method, []string{"脚本启动", "兼容层启动"}).Changed() {
					e.compatibility = method == "兼容层启动"
				}
				if !e.compatibility {
					e.row(c, "script")
				} else {
					runner := "Wine"
					if e.proton {
						runner = "Proton + umu"
					}
					ui.Row(c).Gap(8).Children(func() {
						if ui.Select(c, &runner, []string{"Wine", "Proton + umu"}).Width(190).Changed() {
							proton := runner == "Proton + umu"
							if e.proton != proton {
								e.set("tool", "")
							}
							e.proton = proton
							e.fillUmu()
						}
						e.toolSelect(c)
						if ui.Button(c, "扫描工具").Disabled(e.scanning).Clicked() {
							e.scan()
						}
					})
					for _, key := range []string{"tool", "prefix", "exe", "args", "cwd"} {
						e.row(c, key)
					}
					if e.proton {
						e.row(c, "umu")
						if e.value("umu") == "" {
							ui.Text(c, "未检测到 umu-run，请安装或手动选择；不会自动下载。").FontSize(12)
						}
					}
					if ui.Checkbox(c, &e.advanced, "显示／性能与高级设置").Changed() {
						c.Invalidate()
					}
					if e.advanced {
						e.renderGraphicsAPI(c)
						ui.Text(c, "性能选项遵循工具；同步机制可通过兼容工具支持的环境变量配置。").FontSize(12)
						ui.Row(c).Gap(16).Children(func() { ui.Checkbox(c, &e.gamemode, "GameMode"); ui.Checkbox(c, &e.mangohud, "启用 MangoHud") })
						if e.mangohud {
							e.row(c, "mangohud_config")
							ui.Text(c, "需要系统／umu 环境中已有的 MangoHud；Proton 使用 Vulkan 图层，不注入宿主 LD_PRELOAD。").FontSize(12)
						}
						e.renderEnvironment(c)
						for _, key := range []string{"dpi", "wrapper", "gamescope", "dll", "gameid", "pre", "post"} {
							e.row(c, key)
						}
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Switch(c, &e.wait).Label("等待启动前脚本")
							ui.Text(c, "等待启动前脚本结束后再启动游戏")
						})
						ui.Text(c, "DPI 启动时写入所选 Prefix，共享程序也会受影响；留空保持原值，不自动恢复。").FontSize(12)
						ui.Text(c, "保存不会创建 Prefix；首次启动由 Wine／umu 初始化新路径。共享 Prefix 可能影响其他程序；umu 首次运行可能下载运行环境。").FontSize(12)
					}
				}
				if e.warnings != "" {
					ui.Text(c, e.warnings).Selectable().TextColor(c.Theme().Warning)
				}
				if e.message != "" {
					ui.Text(c, e.message).Selectable()
				}
				ui.Row(c).Gap(12).Children(func() {
					if ui.PrimaryButton(c, "保存方案").Radius(18).Clicked() {
						e.save(true, false)
					}
					if ui.Button(c, "创建快捷方式…").Radius(18).Clicked() {
						e.openShortcuts()
					}
					if ui.Button(c, "取消").Clicked() {
						e.win.Close()
					}
				})
			})
		})
	})
}
func (e *launchEditor) toolSelect(c *ui.Context) {
	value := e.value("tool")
	label := "选择已发现的工具"
	if value != "" {
		label = "自定义路径"
	}
	runner := launch.Wine
	if e.proton {
		runner = launch.Proton
	}
	for _, t := range e.tools {
		if t.Runner == runner && t.Path == value {
			label = t.Name
		}
	}
	parts := ui.SelectBase(c, &value)
	parts.Trigger.MinWidth(220).Padding(10, 14).Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(14).Label("兼容工具").Children(func() { ui.Text(c, label+"  ▾") })
	parts.Popup(func(panel ui.Element) {
		panel.Padding(8).Radius(18).Background(c.Theme().Surface).Border(1, c.Theme().Border).MaxHeight(280).Children(func() {
			desktopScroll(c, nil).MaxHeight(260).Children(func() {
				for _, t := range e.tools {
					if t.Runner == runner {
						parts.Item(t.Path).Children(func() { ui.Text(c, t.Name) })
					}
				}
				parts.Item("\x00browse").Padding(10).Children(func() { ui.Text(c, "浏览自定义路径…") })
			})
		})
	})
	parts.Trigger.Changed() // Apply option input before inspecting the draft value.
	if value == "\x00browse" {
		e.pick("tool")
	} else if value != e.value("tool") {
		e.set("tool", value)
	}
}
func (e *launchEditor) renderEnvironment(c *ui.Context) {
	ui.Column(c).Gap(8).Children(func() {
		ui.Text(c, "环境变量 · 每行一项，值无需加引号")
		remove := -1
		for i := range e.environment {
			r := &e.environment[i]
			ui.Row(c).Key(fmt.Sprintf("env-%d", i)).Gap(8).Children(func() {
				ui.TextInput(c, &r.name).Width(230).Label("变量名")
				ui.TextInput(c, &r.value).Grow(1).MinWidth(0).Label("值")
				if ui.Button(c, "删除").Clicked() {
					remove = i
				}
			})
		}
		if remove >= 0 {
			e.environment = append(e.environment[:remove], e.environment[remove+1:]...)
		}
		if ui.Button(c, "＋ 添加环境变量").Clicked() {
			e.environment = append(e.environment, launchEnvRow{})
		}
	})
}

func (e *launchEditor) renderLutris(c *ui.Context) {
	ui.Column(c).Gap(8).Padding(12).Radius(18).Border(1, c.Theme().Border).Children(func() {
		ui.Text(c, "从 Lutris 导入 · 选择配置立即预览，不修改原配置")
		selected := e.lutrisSelected
		label := fmt.Sprintf("选择 Lutris 配置（%d 项）", len(e.lutris))
		for _, entry := range e.lutris {
			if entry.Path == selected {
				label = entry.Name
			}
		}
		parts := ui.SelectBase(c, &selected)
		parts.Trigger.FillWidth().Padding(10, 14).Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(14).Label("Lutris 配置").Children(func() { ui.Text(c, label+"  ▾") })
		parts.Popup(func(panel ui.Element) {
			panel.Padding(8).Radius(18).Background(c.Theme().Surface).Border(1, c.Theme().Border).MaxHeight(280).Children(func() {
				desktopScroll(c, nil).MaxHeight(260).Children(func() {
					if len(e.lutris) == 0 {
						ui.Text(c, "未发现配置，请刷新或手动选择文件")
					}
					for _, entry := range e.lutris {
						parts.Item(entry.Path).Children(func() {
							name := entry.Name
							if entry.Error != nil {
								name += " · 不可导入"
							}
							ui.Text(c, name)
							ui.Text(c, entry.Path).FontSize(11)
						})
					}
				})
			})
		})
		parts.Trigger.Changed()
		if selected != e.lutrisSelected {
			e.lutrisSelected = selected
			for _, entry := range e.lutris {
				if entry.Path == selected {
					if entry.Error != nil {
						e.message = *entry.Error
					} else {
						e.importLutris(selected, entry.Name)
					}
					break
				}
			}
		}
		for _, entry := range e.lutris {
			if entry.Path == e.lutrisSelected {
				ui.Text(c, "兼容工具："+entry.Tool+"\nPrefix："+entry.Prefix+"\n入口："+entry.Executable).FontSize(12)
				if entry.Error != nil {
					ui.Text(c, *entry.Error)
				}
			}
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "刷新列表").Disabled(e.scanning).Clicked() {
				e.scan()
			}
			if ui.Button(c, "手动选择 YAML 文件…").Clicked() {
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: e.win, Title: "选择 Lutris 游戏 YAML 配置", Filters: []mygo.FileFilter{{Name: "YAML", Extensions: []string{"yml", "yaml"}}}})
					e.app.Update(func() {
						if err != nil {
							e.message = err.Error()
						} else if len(paths) > 0 {
							e.lutrisSelected = paths[0]
							e.importLutris(paths[0], "")
						}
						e.win.Invalidate()
					})
				}()
			}
			if ui.Button(c, "收起").Clicked() {
				e.lutrisOpen = false
			}
		})
	})
}
func (e *launchEditor) importLutris(path, name string) {
	if e.pending {
		return
	}
	e.pending = true
	e.message = "正在读取导入预览…"
	game := e.game
	go func() {
		preview, err := launch.ImportLutris(path, game)
		e.app.Update(func() {
			e.pending = false
			if err != nil {
				e.message = err.Error()
			} else {
				e.applyImport(preview, name)
			}
			e.win.Invalidate()
		})
	}()
}

func (e *launchEditor) applyImport(preview launch.ImportPreview, name string) {
	if name != "" {
		preview.Profile.Name = name
	}
	e.load(preview.Profile)
	e.advanced = true
	list := func(items []string) string {
		if len(items) == 0 {
			return "无"
		}
		return strings.Join(items, "；")
	}
	e.warnings = "导入预览（尚未保存）\n已识别：" + list(preview.Recognized) + "\n需补选：" + list(preview.Missing) + "\n暂不支持：" + list(preview.Unsupported)
	e.message = "请核对所有字段后保存；原 Lutris 配置不会被修改。"
}

type launchShortcutDialog struct {
	app                           *App
	game                          string
	win                           *mygo.Window
	previewRevision               uint64
	profiles                      []launch.Profile
	selected                      string
	menu, desktop, pending        bool
	locations                     launch.Locations
	executable, filename, message string
	name, keywords                string
}

func (e *launchEditor) openShortcuts() {
	if e.pending {
		return
	}
	s := launchUIs[e.app]
	if s == nil || len(s.profiles[e.game]) == 0 {
		e.message = "请先保存一个启动方案，再创建快捷方式"
		return
	}
	e.app.openLaunchShortcuts(e.game)
}

func (a *App) openLaunchShortcuts(code string) {
	s := launchUIs[a]
	if s == nil || s.manager == nil || s.pending[code] || s.shortcutOpening[code] || a.maintenance || a.restartRequired {
		return
	}
	if d := s.shortcuts[code]; d != nil {
		d.win.Show()
		d.win.Focus()
		return
	}
	if len(s.profiles[code]) == 0 {
		s.message[code] = "请先保存一个启动方案，再创建快捷方式"
		a.openLaunchEditor(code)
		return
	}
	s.shortcutOpening[code] = true
	go func() {
		locations := launch.DiscoverLocations()
		executable, err := os.Executable()
		a.Update(func() {
			if launchUIs[a] != s {
				return
			}
			s.shortcutOpening[code] = false
			if err != nil {
				s.message[code] = err.Error()
				return
			}
			d := &launchShortcutDialog{app: a, game: code, profiles: append([]launch.Profile(nil), s.profiles[code]...), menu: true, locations: locations, executable: executable}
			d.keywords = strings.Join(launch.DefaultShortcutKeywords(code), ", ")
			d.win = mygo.NewWindow(mygo.WindowOptions{Title: "创建游戏快捷方式", Width: 660, Height: 640, Content: ui.View(d.view)})
			s.shortcuts[code] = d
			d.win.OnClosed(func() {
				if s.shortcuts[code] == d {
					delete(s.shortcuts, code)
				}
			})
			d.win.Focus()
			d.preview()
		})
	}()
}
func (d *launchShortcutDialog) spec() launch.Shortcut {
	var profile *launch.Profile
	for _, p := range d.profiles {
		if p.ID == d.selected {
			v := p
			profile = &v
			break
		}
	}
	return launch.Shortcut{Game: d.game, Profile: profile, Data: d.app.Root, Executable: d.executable, DisplayName: d.name, Keywords: strings.FieldsFunc(d.keywords, func(r rune) bool { return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' || r == '\r' })}
}
func (d *launchShortcutDialog) preview() {
	d.previewRevision++
	revision := d.previewRevision
	spec := d.spec()
	go func() {
		name, err := spec.Filename()
		d.app.Update(func() {
			if d.previewRevision != revision {
				return
			}
			if err != nil {
				d.message = err.Error()
			} else {
				d.filename = name
			}
			d.win.Invalidate()
		})
	}()
}
func (d *launchShortcutDialog) create() {
	if d.pending {
		return
	}
	if !d.menu && !d.desktop {
		d.message = "请至少选择一个快捷方式位置"
		return
	}
	d.pending = true
	spec := d.spec()
	loc := d.locations
	menu, desktop := d.menu, d.desktop
	id := d.selected
	m := launchUIs[d.app].manager
	go func() {
		message := ""
		err := func() error {
			profiles, err := m.Profiles(spec.Game)
			if err != nil {
				return err
			}
			p, err := m.DefaultProfile(spec.Game)
			if err != nil {
				return err
			}
			if id != "" {
				p = nil
				for _, v := range profiles {
					if v.ID == id {
						v := v
						p = &v
						break
					}
				}
			}
			if p == nil {
				return fmt.Errorf("启动方案已删除，请重新打开快捷方式对话框")
			}
			if _, err = launch.BuildSnapshot(*p); err != nil {
				return err
			}
			if id != "" {
				spec.Profile = p
			}
			icon := assetBytes("games/" + spec.Game + "-icon.jpg")
			if len(icon) == 0 {
				return fmt.Errorf("缺少游戏图标")
			}
			results, err := spec.Create(loc, menu, desktop, icon)
			if err != nil {
				return err
			}
			lines := []string{}
			for _, r := range results {
				if r.Err != nil {
					lines = append(lines, "创建失败："+r.Path+"\n"+r.Err.Error())
				} else {
					lines = append(lines, "已创建／更新："+r.Path)
				}
			}
			message = strings.Join(lines, "\n")
			return nil
		}()
		d.app.Update(func() {
			d.pending = false
			if err != nil {
				d.message = err.Error()
			} else {
				d.message = message
			}
			d.win.Invalidate()
		})
	}()
}
func (d *launchShortcutDialog) view(c *ui.Context) {
	s := launchUIs[d.app]
	if s == nil {
		return
	}
	d.app.colors(c)
	ui.Column(c).Fill().Background(c.Theme().Background).Padding(24).Children(func() {
		desktopScroll(c, nil).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Disabled(d.pending).Children(func() {
				ui.Text(c, "创建游戏快捷方式").FontSize(24)
				ui.Text(c, "仅使用已保存方案；点击快捷方式直接启动，不打开管理器或托盘。").FontSize(12)
				old := d.selected
				launchProfileSelect(c, &d.selected, d.profiles, true)
				if old != d.selected {
					d.preview()
				}
				ui.Text(c, "快捷方式名称").FontSize(12).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &d.name).Label("快捷方式名称").Placeholder(d.spec().Name()).FillWidth().Radius(10)
				ui.Text(c, "留空使用游戏名；可改成“ys”或你习惯的名称。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
				ui.Text(c, "搜索关键词").FontSize(12).TextColor(c.Theme().TextMuted)
				ui.TextInput(c, &d.keywords).Label("搜索关键词").Placeholder("例如：ys, 原神, genshin").FillWidth().Radius(10)
				ui.Text(c, "多个关键词用逗号分隔；自动保留游戏名和常用缩写。支持关键词索引的应用菜单可按 ys 搜到原神。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
				ui.Checkbox(c, &d.menu, "应用菜单")
				ui.Text(c, filepath.Join(d.locations.Applications, d.filename)).FontSize(12)
				if d.locations.Desktop != "" {
					ui.Checkbox(c, &d.desktop, "同时添加到桌面")
					ui.Text(c, filepath.Join(d.locations.Desktop, d.filename)).FontSize(12)
				} else {
					ui.Text(c, "桌面选项不可用：未配置桌面目录或目录不存在。").FontSize(12)
				}
				ui.Text(c, "启动成功提交或失败时发送通知。部分桌面需右键选择“允许启动”。移动程序后请重新创建快捷方式。").FontSize(12)
				if d.message != "" {
					ui.Text(c, d.message).Selectable()
				}
				ui.Row(c).Gap(8).Children(func() {
					if ui.PrimaryButton(c, "创建／更新快捷方式").Clicked() {
						d.create()
					}
					if ui.Button(c, "关闭").Clicked() {
						d.win.Close()
					}
				})
			})
		})
	})
}
