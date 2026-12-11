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
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// UI state belongs to the MyGo main thread. Managers and immutable work inputs
// may cross threads; no filesystem or service-manager calls run in a view.
var launchUIs = map[*App]*launchUIState{}
var launchGames = []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"}

type launchUIState struct {
	manager           *launch.Manager
	known             map[string]bool
	revision          map[string]uint64
	ready, polling    bool
	pending           map[string]bool
	sessions          map[string]*launch.Session
	profiles          map[string][]launch.Profile
	defaults          map[string]string
	errors            map[string]string
	message           map[string]string
	confirming        map[string]bool
	confirmSignals    map[string]*ui.Signal[bool]
	viewSignals       map[string]*ui.Signal[int]
	profileSignals    map[string]*ui.Signal[int]
	profileSelections map[string]*ui.Signal[string]
	readySignal       *ui.Signal[bool]
	editors           map[string]*launchEditor
	shortcuts         map[string]*launchShortcutDialog
	shortcutOpening   map[string]bool
	calendars         map[string]*playtimeCalendar
	playtimeGame      string
	theme             ui.Theme
	done              chan struct{}
}

func newLaunchUIState() *launchUIState {
	return &launchUIState{known: map[string]bool{}, revision: map[string]uint64{}, pending: map[string]bool{}, sessions: map[string]*launch.Session{}, profiles: map[string][]launch.Profile{}, defaults: map[string]string{}, errors: map[string]string{}, message: map[string]string{}, confirming: map[string]bool{}, confirmSignals: map[string]*ui.Signal[bool]{}, viewSignals: map[string]*ui.Signal[int]{}, profileSignals: map[string]*ui.Signal[int]{}, profileSelections: map[string]*ui.Signal[string]{}, editors: map[string]*launchEditor{}, shortcuts: map[string]*launchShortcutDialog{}, shortcutOpening: map[string]bool{}, calendars: map[string]*playtimeCalendar{}, theme: *ui.DarkTheme(), done: make(chan struct{})}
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
			s.applyPoll(revisions, available, results)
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
	wasReady := s.ready
	changed := wasReady != (available == nil)
	s.ready = available == nil
	if changed && s.readySignal != nil {
		s.readySignal.Set(s.ready)
	}
	message := ""
	if available != nil {
		message = "启动服务不可用：" + available.Error()
	}
	globalChanged := wasReady != (available == nil) || s.message[""] != message
	changed = changed || s.message[""] != message
	s.message[""] = message
	if globalChanged {
		for _, code := range launchGames {
			if signal := s.viewSignals[code]; signal != nil {
				signal.Set(signal.Peek() + 1)
			}
		}
	}
	for code, r := range results {
		if s.revision[code] != revisions[code] || s.pending[code] {
			continue
		}
		errorText := ""
		if r.err != nil {
			errorText = r.err.Error()
		}
		gameChanged := s.errors[code] != errorText
		profilesChanged := false
		if r.err != nil {
			s.errors[code] = errorText
		} else {
			profilesChanged = !reflect.DeepEqual(s.profiles[code], r.profiles)
			gameChanged = gameChanged || !s.known[code] ||
				!reflect.DeepEqual(s.sessions[code], r.session) || profilesChanged || s.defaults[code] != r.def
			delete(s.errors, code)
			s.known[code] = true
			s.sessions[code], s.profiles[code], s.defaults[code] = r.session, r.profiles, r.def
		}
		p := s.calendar(code)
		historyError := ""
		if r.historyErr != nil {
			historyError = r.historyErr.Error()
		}
		historyChanged := p.err != historyError
		p.err = historyError
		if r.historyErr == nil {
			summaryChanged := !reflect.DeepEqual(p.summary, r.summary)
			historyChanged = historyChanged || summaryChanged
			changed = changed || summaryChanged
			p.summary = r.summary
		}
		if historyChanged {
			p.changed()
		}
		changed = changed || gameChanged || historyChanged
		if gameChanged && s.viewSignals[code] != nil {
			s.viewSignals[code].Set(s.viewSignals[code].Peek() + 1)
		}
		if profilesChanged {
			if signal := s.profileSignals[code]; signal != nil {
				signal.Set(signal.Peek() + 1)
			}
			if editor := s.editors[code]; editor != nil {
				editor.profileRevision.Set(editor.profileRevision.Peek() + 1)
			}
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
			if signal := s.viewSignals[code]; signal != nil {
				signal.Set(signal.Peek() + 1)
			}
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
	if signal := s.viewSignals[code]; signal != nil {
		signal.Set(signal.Peek() + 1)
	}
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
			if signal := s.viewSignals[code]; signal != nil {
				signal.Set(signal.Peek() + 1)
			}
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

func (a *App) renderLaunch(code string) {
	c := ui.Current()
	s := launchUIs[a]
	if s == nil {
		return
	}
	s.theme = *c.Theme()
	if a.pageRevision == nil {
		a.pageRevision = ui.NewSignal(0)
	}
	view := s.viewSignals[code]
	if view == nil {
		view = ui.NewSignal(0)
		s.viewSignals[code] = view
	}
	profiles := s.profileSignals[code]
	if profiles == nil {
		profiles = ui.NewSignal(0)
		s.profileSignals[code] = profiles
	}
	if s.readySignal == nil {
		s.readySignal = ui.NewSignal(s.ready)
	}
	confirm := s.confirmSignals[code]
	if confirm == nil {
		confirm = ui.NewSignal(s.confirming[code])
		s.confirmSignals[code] = confirm
	}
	ui.Column().Key("launch-" + code).Style(style.Gap(8)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
			ui.PrimaryButton(func() string {
				_ = view.Get()
				label := "开始游戏"
				if len(s.profiles[code]) == 0 {
					label = "配置启动"
				}
				if session := s.sessions[code]; session != nil && (session.State.Active() || session.State == launch.Unknown) {
					label = "游戏运行中"
				} else if !s.known[code] {
					label = "正在检查会话"
				}
				return "▶  " + label
			}).Style(style.Height(44), style.Radius(18)).Disabled(func() bool {
				_ = view.Get()
				_ = s.readySignal.Get()
				_ = a.pageRevision.Get()
				return !s.ready || s.pending[code] || a.gameBlocked(code) || s.errors[code] != "" || a.Busy(code)
			}).OnClick(func() { a.launchAction(code, "start") })
			selection := s.profileSelections[code]
			if selection == nil {
				selection = ui.NewSignal(s.defaults[code])
				s.profileSelections[code] = selection
			}
			launchProfileSelectSignal(selection, func() []launch.Profile { return s.profiles[code] }, false, func(selected string) {
				if selected != s.defaults[code] {
					a.setLaunchDefault(code, selected)
				}
			}, profiles)
			featureButton("创建快捷方式").Style(style.Height(44), style.Padding(10, 12), style.Radius(18)).Disabled(func() bool {
				_ = view.Get()
				_ = s.readySignal.Get()
				return !s.ready || s.manager == nil || s.pending[code] || s.shortcutOpening[code] || a.maintenance || a.restartRequired
			}).OnClick(func() {
				a.openLaunchShortcuts(code)
			})
			launchIconButton("settings", "启动设置").OnClick(func() {
				a.openLaunchEditor(code)
			})
			launchIconButton("diagnostic", "启动诊断").OnClick(func() {
				a.openDiagnostic(code)
			})
			ui.Show(func() bool {
				_ = view.Get()
				session := s.sessions[code]
				return session != nil && (session.State.Active() || session.State == launch.Unknown)
			}, func() {
				ui.Button("强制停止").Style(style.Height(44), style.Radius(18)).Disabled(func() bool { _ = view.Get(); return s.pending[code] }).OnClick(func() { s.confirming[code] = true; confirm.Set(true) })
			})
		})
		ui.Text(func() string {
			_ = view.Get()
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
					if len(session.Warnings) != 0 {
						message += " · " + strings.Join(session.Warnings, "；")
					}
				} else {
					message = "启动方案独立于游戏安装；首次使用请配置已有环境"
				}
			}
			return message
		}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Dynamic(func() {
			if !confirm.Get() {
				return
			}
			ui.Column().Style(style.Padding(12), style.Gap(8), style.Radius(18), style.Background(style.Palette.Surface)).Children(func() {
				ui.Text("确认强制停止整个受管会话？未保存进度可能丢失。将停止游戏、前置脚本与清理脚本；共享 Prefix 可能影响其他程序，外部委托进程可能无法停止。")
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.Button("确认停止整个会话").Disabled(s.pending[code]).OnClick(func() { a.launchAction(code, "stop"); confirm.Set(false); s.confirming[code] = false })
					ui.Button("取消").OnClick(func() { s.confirming[code] = false; confirm.Set(false) })
				})
			})
		})
		ui.Show(func() bool {
			_ = view.Get()
			session := s.sessions[code]
			return session != nil && session.State == launch.Unknown
		}, func() {
			ui.Text("状态未知：请先确认游戏和清理进程均已退出，再解除限制。")
			ui.Button("我已确认全部退出，解除限制").Disabled(func() bool { _ = view.Get(); return s.pending[code] }).OnClick(func() { a.launchAction(code, "ack") })
		})
	})
}

// Vector icons do not depend on the system font supplying symbol/emoji glyphs.
func launchIconButton(kind, label string) ui.Element {
	b := ui.ButtonBase().Key(kind).Style(style.Width(44), style.Height(44)).Label(label)
	color := style.Palette.Text
	hovered, pressed := false, false
	b.OnHover(func(in bool) { hovered = in; b.Repaint() })
	b.OnPointer(func(event ui.PointerEvent) {
		if event.Button != 0 {
			return
		}
		switch event.Kind {
		case ui.PointerPress:
			pressed = true
		case ui.PointerRelease, ui.PointerCancel:
			pressed = false
		default:
			return
		}
		b.Repaint()
	})
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		bg := style.Palette.Surface
		if hovered {
			bg = style.Palette.SurfaceHover
		}
		if pressed {
			bg = style.Palette.SurfacePressed
		}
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

func launchProfileSelect(initial string, profiles []launch.Profile, follow bool, onChange func(string)) {
	launchProfileSelectSignal(ui.NewSignal(initial), func() []launch.Profile { return profiles }, follow, onChange, nil)
}

func launchProfileSelectSignal(selected *ui.Signal[string], profiles func() []launch.Profile, follow bool, onChange func(string), revision *ui.Signal[int]) {
	label := func() string {
		if revision != nil {
			_ = revision.Get()
		}
		value := selected.Get()
		if follow && value == "" {
			return "始终使用默认方案"
		}
		for _, p := range profiles() {
			if p.ID == value {
				return p.Name
			}
		}
		return "选择启动方案"
	}
	parts := ui.SelectBase(selected)
	parts.Trigger.Label("启动方案").Style(style.MinWidth(180), style.Height(44), style.Radius(18), style.Padding(10, 14), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).OnChange(func() {
		onChange(selected.Peek())
	}).Children(func() { ui.Text(func() string { return label() + "  ▾" }) })
	parts.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(18), style.MaxHeight(280)).Children(func() {
			ui.ScrollView().Style(style.MaxHeight(260)).Children(func() {
				renderOptions := func() {
					current := profiles()
					if follow {
						parts.Item("").Children(func() { ui.Text("始终使用默认方案") })
					}
					if len(current) == 0 {
						ui.Text("暂无方案，请打开启动设置")
					}
					for _, p := range current {
						parts.Item(p.ID).Style(style.Padding(10), style.Radius(12)).Children(func() { ui.Text(p.Name) })
					}
				}
				if revision != nil {
					ui.Dynamic(func() { _ = revision.Get(); renderOptions() })
				} else {
					renderOptions()
				}
			})
		})
	})
}

func (a *App) setLaunchDefault(code, id string) {
	s := launchUIs[a]
	if s.manager == nil || s.pending[code] {
		return
	}
	s.pending[code] = true
	s.revision[code]++
	if signal := s.viewSignals[code]; signal != nil {
		signal.Set(signal.Peek() + 1)
	}
	m := s.manager
	go func() {
		err := m.SetDefault(code, id)
		a.Update(func() {
			s.pending[code] = false
			s.revision[code]++
			if signal := s.viewSignals[code]; signal != nil {
				signal.Set(signal.Peek() + 1)
			}
			if err != nil {
				s.message[code] = err.Error()
			} else {
				s.defaults[code] = id
				if selection := s.profileSelections[code]; selection != nil {
					selection.Set(id)
				}
			}
			if signal := s.profileSignals[code]; signal != nil {
				signal.Set(signal.Peek() + 1)
			}
			if signal := s.viewSignals[code]; signal != nil {
				signal.Set(signal.Peek() + 1)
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

type launchEnvRow struct{ name, value string }
type launchEditor struct {
	app                                                       *App
	game                                                      string
	win                                                       *mygo.Window
	profile                                                   launch.Profile
	fields                                                    map[string]*string
	fieldSignals                                              map[string]*ui.Signal[string]
	compatSignal, protonSignal, advancedSignal                *ui.Signal[bool]
	gamemodeSignal, mangohudSignal, waitSignal                *ui.Signal[bool]
	environmentRevision                                       *ui.Signal[int]
	lutrisOpenSignal                                          *ui.Signal[bool]
	scanRevision, profileRevision                             *ui.Signal[int]
	profileSelection                                          *ui.Signal[string]
	environment                                               []launchEnvRow
	compatibility, proton, advanced, wait, gamemode, mangohud bool
	pending, scanning, lutrisOpen                             bool
	tools                                                     []launch.Tool
	umu                                                       string
	message, warnings                                         string
	messageSignal, warningsSignal                             *ui.Signal[string]
	pendingSignal, scanningSignal                             *ui.Signal[bool]
	lutris                                                    []launch.LutrisEntry
	lutrisSelected                                            string
}

var launchFieldLabels = map[string]string{
	"name": "方案名称", "script": "可执行脚本（需要 #!；其他配置由脚本负责）", "tool": "Wine 可执行文件 / Proton 目录", "umu": "umu-run（留空自动检测系统与 Lutris）", "prefix": "Prefix 路径（可填写尚不存在的新路径）", "exe": "入口程序", "args": "参数（支持引号，不执行 Shell）", "cwd": "工作目录（留空为入口目录）", "wrapper": "命令包装器", "gamescope": "Gamescope 命令与参数（留空禁用）", "dpi": "DPI（48–768；留空保持原值；96 = 100%，144 = 150%）", "dll": "DLL 覆盖", "gameid": "umu GAMEID", "pre": "启动前脚本", "post": "结束后脚本", "mangohud_config": "MangoHud 配置文件（留空使用默认配置）",
}

func newLaunchEditor(app *App, game string) *launchEditor {
	e := &launchEditor{app: app, game: game}
	e.initOptionSignals()
	return e
}

func (e *launchEditor) load(p launch.Profile) {
	e.initOptionSignals()
	e.profile = p
	e.profileSelection.Set(p.ID)
	e.fields = map[string]*string{}
	for key := range launchFieldLabels {
		v := ""
		e.fields[key] = &v
		if signal := e.fieldSignals[key]; signal != nil {
			signal.Set("")
		}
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
	e.syncOptionSignals()
	if e.environmentRevision != nil {
		e.environmentRevision.Set(e.environmentRevision.Peek() + 1)
	}
}
func (e *launchEditor) syncOptionSignals() {
	if e.compatSignal == nil {
		return
	}
	e.compatSignal.Set(e.compatibility)
	e.protonSignal.Set(e.proton)
	e.advancedSignal.Set(e.advanced)
	e.gamemodeSignal.Set(e.gamemode)
	e.mangohudSignal.Set(e.mangohud)
	e.waitSignal.Set(e.wait)
}
func (e *launchEditor) initOptionSignals() {
	if e.compatSignal != nil {
		return
	}
	e.compatSignal = ui.NewSignal(e.compatibility)
	e.protonSignal = ui.NewSignal(e.proton)
	e.advancedSignal = ui.NewSignal(e.advanced)
	e.gamemodeSignal = ui.NewSignal(e.gamemode)
	e.mangohudSignal = ui.NewSignal(e.mangohud)
	e.waitSignal = ui.NewSignal(e.wait)
	e.pendingSignal = ui.NewSignal(e.pending)
	e.scanningSignal = ui.NewSignal(e.scanning)
	e.messageSignal = ui.NewSignal(e.message)
	e.warningsSignal = ui.NewSignal(e.warnings)
	e.lutrisOpenSignal = ui.NewSignal(e.lutrisOpen)
	e.scanRevision = ui.NewSignal(0)
	e.profileRevision = ui.NewSignal(0)
	e.profileSelection = ui.NewSignal("")
}
func (e *launchEditor) setPending(pending bool) {
	e.pending = pending
	e.pendingSignal.Set(pending)
}
func (e *launchEditor) setScanning(scanning bool) {
	e.scanning = scanning
	e.scanningSignal.Set(scanning)
}
func (e *launchEditor) setMessage(message string) {
	e.message = message
	e.messageSignal.Set(message)
}
func (e *launchEditor) setWarnings(warnings string) {
	e.warnings = warnings
	e.warningsSignal.Set(warnings)
}
func (e *launchEditor) set(key, value string) {
	if p := e.fields[key]; p != nil {
		*p = value
	}
	if signal := e.fieldSignals[key]; signal != nil {
		signal.Set(value)
	}
}

func (e *launchEditor) fieldSignal(key string) *ui.Signal[string] {
	if e.fieldSignals == nil {
		e.fieldSignals = make(map[string]*ui.Signal[string])
	}
	if e.fieldSignals[key] == nil {
		e.fieldSignals[key] = ui.NewSignal(e.value(key))
	}
	return e.fieldSignals[key]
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

func (e *launchEditor) renderGraphicsAPI() {
	args, err := launch.SplitWords(e.value("args"))
	dx12 := false
	for _, arg := range args {
		if arg == "-use-d3d12" || arg == "-force-d3d12" {
			dx12 = true
		}
	}
	selected := ui.NewSignal(dx12)
	ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Switch(selected, "使用 DX12 启动").Disabled(err != nil).OnChange(func() {
			if err := e.setDX12(selected.Peek()); err != nil {
				e.setMessage(err.Error())
			}
		})
	})
	ui.Text("开启使用 -use-d3d12；关闭使用 -force-d3d11。保存方案后生效，不自动启动游戏。").Style(style.FontSize(12))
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
	e := newLaunchEditor(a, code)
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
	e.setScanning(true)
	go func() {
		tools := launch.DiscoverTools()
		umu := launch.DiscoverUmu()
		entries := launch.DiscoverLutris()
		e.app.Update(func() {
			e.setScanning(false)
			e.tools = tools
			e.umu = umu
			e.lutris = entries
			e.fillUmu()
			if e.scanRevision != nil {
				e.scanRevision.Set(e.scanRevision.Peek() + 1)
			}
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
	e.setPending(true)
	s.revision[e.game]++
	e.setMessage("正在处理…")
	m := s.manager
	go func() {
		err := fn(m)
		profiles, readErr := m.Profiles(e.game)
		def, _ := m.DefaultProfile(e.game)
		e.app.Update(func() {
			e.setPending(false)
			s.revision[e.game]++
			if err != nil {
				e.setMessage(err.Error())
			} else {
				e.setMessage("操作完成，下次启动生效")
				if done != nil {
					done()
				}
			}
			if readErr == nil {
				s.profiles[e.game] = profiles
				e.profileRevision.Set(e.profileRevision.Peek() + 1)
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
		e.setMessage(err.Error())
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
		e.profileSelection.Set(p.ID)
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
				e.setMessage(err.Error())
			} else if len(paths) > 0 {
				e.set(key, paths[0])
			}
			e.win.Invalidate()
		})
	}()
}
func (e *launchEditor) row(key string) {
	ui.Column().Key(key).Style(style.Gap(4)).Children(func() {
		ui.Text(launchFieldLabels[key]).Style(style.FontSize(13))
		ui.Row().Style(style.Gap(8)).Children(func() {
			signal := e.fieldSignal(key)
			ui.TextInput(signal).Style(style.Grow(1), style.MinWidth(0), style.Radius(14)).Label(launchFieldLabels[key]).OnChange(func() { e.set(key, signal.Peek()) })
			switch key {
			case "script", "tool", "umu", "prefix", "exe", "cwd", "pre", "post", "mangohud_config":
				ui.Button("选择…").Style(style.Radius(14)).OnClick(func() {
					e.pick(key)
				})
			}
		})
	})
}
func (e *launchEditor) view() {
	e.initOptionSignals()
	s := launchUIs[e.app]
	if s == nil {
		return
	}
	e.app.colors()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
		desktopScroll(nil).Style(style.Grow(1)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Disabled(e.pendingSignal.Get).Children(func() {
				ui.Text("启动设置").Style(style.FontSize(24))
				ui.Text("方案独立于游戏安装；只使用已有工具，不会安装组件或修改 Lutris 原配置。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				launchProfileSelectSignal(e.profileSelection, func() []launch.Profile {
					_ = e.profileRevision.Get()
					return s.profiles[e.game]
				}, false, func(selected string) {
					for _, p := range s.profiles[e.game] {
						if p.ID == selected {
							e.setWarnings("")
							e.load(p)
							break
						}
					}
				}, e.profileRevision)
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
					ui.Button("新建").OnClick(func() {
						e.setWarnings("")
						e.load(launch.ScriptProfile(e.game))
					})
					ui.Button("复制").OnClick(func() {
						p, err := e.draft()
						if err != nil {
							e.setMessage(err.Error())
						} else {
							p.ID = launch.ScriptProfile(e.game).ID
							p.Name += " 副本"
							e.setWarnings("")
							e.load(p)
						}
					})
					ui.Button("删除").OnClick(func() {
						id := e.profile.ID
						e.work(func(m *launch.Manager) error { return m.DeleteProfile(id) }, func() {
							e.setWarnings("")
							e.load(launch.ScriptProfile(e.game))
						})
					})
					ui.Button("设为默认").OnClick(func() {
						e.save(false, true)
					})
					ui.Button("从 Lutris 导入…").OnClick(func() {
						e.lutrisOpen = !e.lutrisOpen
						e.lutrisOpenSignal.Set(e.lutrisOpen)
						if e.lutrisOpen {
							e.scan()
						}
					})
				})
				ui.Show(e.lutrisOpenSignal.Get, func() {
					ui.DynamicOn(e.scanRevision.Get, func(int) { e.renderLutris() })
				})
				e.row("name")
				method := ui.NewSignal("脚本启动")
				if e.compatibility {
					method.Set("兼容层启动")
				}
				ui.Watch(e.compatSignal.Get, func(value, _ bool) {
					if value {
						method.Set("兼容层启动")
					} else {
						method.Set("脚本启动")
					}
				})
				ui.Select(method, []string{"脚本启动", "兼容层启动"}).OnChange(func() {
					e.compatibility = method.Peek() == "兼容层启动"
					e.compatSignal.Set(e.compatibility)
				})
				ui.DynamicOn(e.compatSignal.Get, func(compat bool) {
					if !compat {
						e.row("script")
						return
					}
					runner := ui.NewSignal("Wine")
					if e.protonSignal.Peek() {
						runner.Set("Proton + umu")
					}
					ui.Watch(e.protonSignal.Get, func(proton, _ bool) {
						if proton {
							runner.Set("Proton + umu")
						} else {
							runner.Set("Wine")
						}
					})
					ui.Row().Style(style.Gap(8)).Children(func() {
						ui.Select(runner, []string{"Wine", "Proton + umu"}).Style(style.Width(190)).OnChange(func() {
							proton := runner.Peek() == "Proton + umu"
							if e.proton != proton {
								e.set("tool", "")
							}
							e.proton = proton
							e.fillUmu()
							e.protonSignal.Set(proton)
						})
						ui.DynamicOn(e.protonSignal.Get, func(bool) { e.toolSelect() })
						ui.Button("扫描工具").Disabled(e.scanningSignal.Get).OnClick(func() { e.scan() })
					})
					for _, key := range []string{"tool", "prefix", "exe", "args", "cwd"} {
						e.row(key)
					}
					ui.Show(e.protonSignal.Get, func() {
						e.row("umu")
						ui.Show(func() bool { return e.fieldSignal("umu").Get() == "" }, func() {
							ui.Text("未检测到 umu-run，请安装或手动选择；不会自动下载。").Style(style.FontSize(12))
						})
					})
					ui.Checkbox(e.advancedSignal, "显示／性能与高级设置").OnChange(func() { e.advanced = e.advancedSignal.Peek() })
					ui.Show(e.advancedSignal.Get, func() {
						e.renderGraphicsAPI()
						ui.Text("性能选项遵循工具；同步机制可通过兼容工具支持的环境变量配置。").Style(style.FontSize(12))
						ui.Row().Style(style.Gap(16)).Children(func() {
							ui.Checkbox(e.gamemodeSignal, "GameMode").OnChange(func() { e.gamemode = e.gamemodeSignal.Peek() })
							ui.Checkbox(e.mangohudSignal, "启用 MangoHud").OnChange(func() { e.mangohud = e.mangohudSignal.Peek() })
						})
						ui.Show(e.mangohudSignal.Get, func() {
							e.row("mangohud_config")
							ui.Text("需要系统／umu 环境中已有的 MangoHud；Proton 使用 Vulkan 图层，不注入宿主 LD_PRELOAD。").Style(style.FontSize(12))
						})
						e.renderEnvironment()
						for _, key := range []string{"dpi", "wrapper", "gamescope", "dll", "gameid", "pre", "post"} {
							e.row(key)
						}
						ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.Switch(e.waitSignal, "等待启动前脚本").OnChange(func() { e.wait = e.waitSignal.Peek() })
							ui.Text("等待启动前脚本结束后再启动游戏")
						})
						ui.Text("DPI 启动时写入所选 Prefix，共享程序也会受影响；留空保持原值，不自动恢复。").Style(style.FontSize(12))
						ui.Text("保存不会创建 Prefix；首次启动由 Wine／umu 初始化新路径。共享 Prefix 可能影响其他程序；umu 首次运行可能下载运行环境。").Style(style.FontSize(12))
					})
				})
				ui.Show(func() bool { return e.warningsSignal.Get() != "" }, func() {
					ui.Text(e.warningsSignal.Get).Selectable().Style(style.TextColor(style.Palette.Warning))
				})
				ui.Show(func() bool { return e.messageSignal.Get() != "" }, func() {
					ui.Text(e.messageSignal.Get).Selectable()
				})
				ui.Row().Style(style.Gap(12)).Children(func() {
					ui.PrimaryButton("保存方案").Style(style.Radius(18)).OnClick(func() {
						e.save(true, false)
					})
					ui.Button("创建快捷方式…").Style(style.Radius(18)).OnClick(func() {
						e.openShortcuts()
					})
					ui.Button("取消").OnClick(func() {
						e.win.Close()
					})
				})
			})
		})
	})
}
func (e *launchEditor) toolSelect() {
	selected := ui.NewSignal(e.value("tool"))
	runner := launch.Wine
	if e.proton {
		runner = launch.Proton
	}
	label := func() string {
		_ = e.scanRevision.Get()
		value := selected.Get()
		for _, tool := range e.tools {
			if tool.Runner == runner && tool.Path == value {
				return tool.Name
			}
		}
		if value != "" && value != "\x00browse" {
			return "自定义路径"
		}
		return "选择已发现的工具"
	}
	parts := ui.SelectBase(selected)
	parts.Trigger.Label("兼容工具").Style(style.MinWidth(220), style.Padding(10, 14), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(14)).OnChange(func() {
		value := selected.Peek()
		if value == "\x00browse" {
			selected.Set(e.value("tool"))
			e.pick("tool")
		} else {
			e.set("tool", value)
		}
	}).Children(func() { ui.Text(func() string { return label() + "  ▾" }) })
	parts.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(8), style.Radius(18), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.MaxHeight(280)).Children(func() {
			ui.ScrollView().Style(style.MaxHeight(260)).Children(func() {
				ui.Dynamic(func() {
					_ = e.scanRevision.Get()
					for _, tool := range e.tools {
						if tool.Runner == runner {
							parts.Item(tool.Path).Children(func() { ui.Text(tool.Name) })
						}
					}
					parts.Item("\x00browse").Style(style.Padding(10)).Children(func() { ui.Text("浏览自定义路径…") })
				})
			})
		})
	})
	ui.Watch(e.fieldSignal("tool").Get, func(value, _ string) { selected.Set(value) })
}

func (e *launchEditor) renderEnvironment() {
	if e.environmentRevision == nil {
		e.environmentRevision = ui.NewSignal(0)
	}
	ui.Column().Style(style.Gap(8)).Children(func() {
		ui.Text("环境变量 · 每行一项，值无需加引号")
		ui.DynamicOn(e.environmentRevision.Get, func(int) {
			for i := range e.environment {
				name := ui.NewSignal(e.environment[i].name)
				value := ui.NewSignal(e.environment[i].value)
				ui.Row().Key(fmt.Sprintf("env-%d", i)).Style(style.Gap(8)).Children(func() {
					ui.TextInput(name).Style(style.Width(230)).Label("变量名").OnChange(func() { e.environment[i].name = name.Peek() })
					ui.TextInput(value).Style(style.Grow(1), style.MinWidth(0)).Label("值").OnChange(func() { e.environment[i].value = value.Peek() })
					ui.Button("删除").OnClick(func() {
						e.environment = append(e.environment[:i], e.environment[i+1:]...)
						e.environmentRevision.Set(e.environmentRevision.Peek() + 1)
					})
				})
			}
		})
		ui.Button("＋ 添加环境变量").OnClick(func() {
			e.environment = append(e.environment, launchEnvRow{})
			e.environmentRevision.Set(e.environmentRevision.Peek() + 1)
		})
	})
}

func (e *launchEditor) renderLutris() {
	ui.Column().Style(style.Gap(8), style.Padding(12), style.Radius(18), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
		ui.Text("从 Lutris 导入 · 选择配置立即预览，不修改原配置")
		selected := ui.NewSignal(e.lutrisSelected)
		label := func() string {
			value := selected.Get()
			for _, entry := range e.lutris {
				if entry.Path == value {
					return entry.Name
				}
			}
			return fmt.Sprintf("选择 Lutris 配置（%d 项）", len(e.lutris))
		}
		parts := ui.SelectBase(selected)
		parts.Trigger.Label("Lutris 配置").Style(style.Width(style.Fill), style.Padding(10, 14), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(14)).OnChange(func() {
			value := selected.Peek()
			if value == e.lutrisSelected {
				return
			}
			e.lutrisSelected = value
			for _, entry := range e.lutris {
				if entry.Path == value {
					if entry.Error != nil {
						e.setMessage(*entry.Error)
					} else {
						e.importLutris(value, entry.Name)
					}
					break
				}
			}
		}).Children(func() { ui.Text(func() string { return label() + "  ▾" }) })
		parts.Popup(func(panel ui.Element) {
			panel.Style(style.Padding(8), style.Radius(18), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.MaxHeight(280)).Children(func() {
				ui.ScrollView().Style(style.MaxHeight(260)).Children(func() {
					if len(e.lutris) == 0 {
						ui.Text("未发现配置，请刷新或手动选择文件")
					}
					for _, entry := range e.lutris {
						parts.Item(entry.Path).Children(func() {
							name := entry.Name
							if entry.Error != nil {
								name += " · 不可导入"
							}
							ui.Text(name)
							ui.Text(entry.Path).Style(style.FontSize(11))
						})
					}
				})
			})
		})
		ui.DynamicOn(selected.Get, func(value string) {
			for _, entry := range e.lutris {
				if entry.Path == value {
					ui.Text("兼容工具：" + entry.Tool + "\nPrefix：" + entry.Prefix + "\n入口：" + entry.Executable).Style(style.FontSize(12))
					if entry.Error != nil {
						ui.Text(*entry.Error)
					}
				}
			}
		})
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.Button("刷新列表").Disabled(e.scanningSignal.Get).OnClick(func() {
				e.scan()
			})
			ui.Button("手动选择 YAML 文件…").OnClick(func() {
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: e.win, Title: "选择 Lutris 游戏 YAML 配置", Filters: []mygo.FileFilter{{Name: "YAML", Extensions: []string{"yml", "yaml"}}}})
					e.app.Update(func() {
						if err != nil {
							e.setMessage(err.Error())
						} else if len(paths) > 0 {
							e.lutrisSelected = paths[0]
							selected.Set(paths[0])
							e.importLutris(paths[0], "")
						}
						e.win.Invalidate()
					})
				}()
			})
			ui.Button("收起").OnClick(func() {
				e.lutrisOpen = false
				e.lutrisOpenSignal.Set(false)
			})
		})
	})
}
func (e *launchEditor) importLutris(path, name string) {
	if e.pending {
		return
	}
	e.setPending(true)
	e.setMessage("正在读取导入预览…")
	game := e.game
	go func() {
		preview, err := launch.ImportLutris(path, game)
		e.app.Update(func() {
			e.setPending(false)
			if err != nil {
				e.setMessage(err.Error())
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
	e.advancedSignal.Set(true)
	list := func(items []string) string {
		if len(items) == 0 {
			return "无"
		}
		return strings.Join(items, "；")
	}
	e.setWarnings("导入预览（尚未保存）\n已识别：" + list(preview.Recognized) + "\n需补选：" + list(preview.Missing) + "\n暂不支持：" + list(preview.Unsupported))
	e.setMessage("请核对所有字段后保存；原 Lutris 配置不会被修改。")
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
	filenameSignal, messageSignal *ui.Signal[string]
	pendingSignal                 *ui.Signal[bool]
}

func (e *launchEditor) openShortcuts() {
	if e.pending {
		return
	}
	s := launchUIs[e.app]
	if s == nil || len(s.profiles[e.game]) == 0 {
		e.setMessage("请先保存一个启动方案，再创建快捷方式")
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
			d := &launchShortcutDialog{app: a, game: code, profiles: append([]launch.Profile(nil), s.profiles[code]...), menu: true, locations: locations, executable: executable, keywords: strings.Join(launch.DefaultShortcutKeywords(code), ", ")}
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
func (d *launchShortcutDialog) syncDisplay() {
	if d.filenameSignal != nil {
		d.filenameSignal.Set(d.filename)
	}
	if d.messageSignal != nil {
		d.messageSignal.Set(d.message)
	}
	if d.pendingSignal != nil {
		d.pendingSignal.Set(d.pending)
	}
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
			d.syncDisplay()
		})
	}()
}
func (d *launchShortcutDialog) create() {
	if d.pending {
		return
	}
	if !d.menu && !d.desktop {
		d.message = "请至少选择一个快捷方式位置"
		d.syncDisplay()
		return
	}
	d.pending = true
	d.syncDisplay()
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
			d.syncDisplay()
		})
	}()
}
func (d *launchShortcutDialog) view() {
	s := launchUIs[d.app]
	if s == nil {
		return
	}
	d.app.colors()
	name := ui.NewSignal(d.name)
	keywords := ui.NewSignal(d.keywords)
	menu := ui.NewSignal(d.menu)
	desktop := ui.NewSignal(d.desktop)
	d.filenameSignal = ui.NewSignal(d.filename)
	d.messageSignal = ui.NewSignal(d.message)
	d.pendingSignal = ui.NewSignal(d.pending)
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background), style.Padding(24)).Children(func() {
		desktopScroll(nil).Style(style.Grow(1)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Disabled(d.pendingSignal.Get).Children(func() {
				ui.Text("创建游戏快捷方式").Style(style.FontSize(24))
				ui.Text("仅使用已保存方案；点击快捷方式直接启动，不打开管理器或托盘。").Style(style.FontSize(12))
				launchProfileSelect(d.selected, d.profiles, true, func(selected string) {
					if d.selected != selected {
						d.selected = selected
						d.preview()
					}
				})
				ui.Text("快捷方式名称").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.TextInput(name).Placeholder(d.spec().Name()).Label("快捷方式名称").Style(style.Width(style.Fill), style.Radius(10)).OnChange(func() { d.name = name.Peek(); d.preview() })
				ui.Text("留空使用游戏名；自定义名称也会保留游戏正式名，桌面可按游戏名搜索。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				ui.Text("桌面搜索按名称匹配，游戏正式名会自动保留；关键词只作旧菜单别名兼容。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.TextInput(keywords).Placeholder("可选别名：ys, genshin").Label("兼容关键词").Style(style.Width(style.Fill), style.Radius(10)).OnChange(func() { d.keywords = keywords.Peek(); d.preview() })
				ui.Checkbox(menu, "应用菜单").OnChange(func() { d.menu = menu.Peek() })
				ui.Text(func() string { return filepath.Join(d.locations.Applications, d.filenameSignal.Get()) }).Style(style.FontSize(12))
				if d.locations.Desktop != "" {
					ui.Checkbox(desktop, "同时添加到桌面").OnChange(func() { d.desktop = desktop.Peek() })
					ui.Text(func() string { return filepath.Join(d.locations.Desktop, d.filenameSignal.Get()) }).Style(style.FontSize(12))
				} else {
					ui.Text("桌面选项不可用：未配置桌面目录或目录不存在。").Style(style.FontSize(12))
				}
				ui.Text("启动成功提交或失败时发送通知。部分桌面需右键选择“允许启动”。移动程序后请重新创建快捷方式。").Style(style.FontSize(12))
				ui.Dynamic(func() {
					if message := d.messageSignal.Get(); message != "" {
						ui.Text(message).Selectable()
					}
				})
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.PrimaryButton("创建／更新快捷方式").OnClick(func() {
						d.create()
					})
					ui.Button("关闭").OnClick(func() {
						d.win.Close()
					})
				})
			})
		})
	})
}
