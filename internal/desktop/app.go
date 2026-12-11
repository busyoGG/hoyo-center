// Package desktop implements Hoyo Center's native, in-process Go desktop UI.
package desktop

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// App owns the resident services independently of the visible game page.
// Hooks run on the main thread; configure them before Run.
type App struct {
	Root               string
	Engine             *updater.Engine
	Games              []updater.Game
	SelectedCode       string
	selectedSignal     *ui.Signal[string]
	gamesRevision      *ui.Signal[int]
	pageRevision       *ui.Signal[int]
	routeRevision      *ui.Signal[int]
	backupOpenSignal   *ui.Signal[bool]
	appearanceRevision *ui.Signal[int]
	appearanceContext  *ui.Context
	appearanceButton   ui.Element
	appearanceTarget   string
	appearanceSaveMu   sync.Mutex
	appearanceSaveSeq  uint64
	systemDarkTarget   bool
	systemDarkPending  bool
	Window             *mygo.Window
	AddGameActions     func(string)
	AddSidebar         func()
	RenderPage         func(string) bool
	Blocked            func(string) bool
	OnSelect           func(string)
	OnReady            func()

	wikiGame                                string
	wikiPages                               map[string]*wikiView
	backupPage                              *backupUI
	maintenance                             bool
	restartRequired                         bool
	MaintenanceLease                        *apppaths.ProcessLease
	diagnostic                              *diagnosticUI
	verificationActive                      bool
	accountSync                             map[string]*accountAutoSync
	detailRefresh                           *detailRefreshUI
	broadcasts                              *broadcastUI
	reminders                               *reminderUI
	shaderPages                             map[string]*shaderPage
	shaderGame                              string
	screenshotGame                          string
	screenshots                             map[string]*screenshotUI
	pages                                   map[string]*page
	theme                                   appearance
	tray                                    *mygo.Tray
	running, quitting, exiting, exitConfirm bool
	cancel                                  context.CancelFunc
	ctx                                     context.Context
	tasks                                   sync.WaitGroup
	startupError                            string
	systemDark                              bool
	exitSignal                              *ui.Signal[bool]
	exitProgress                            *ui.Signal[bool]
}

func New(root string) (*App, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	engine, err := updater.New(abs)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &App{Root: abs, Engine: engine, pages: make(map[string]*page), theme: loadAppearance(), ctx: ctx, cancel: cancel}, nil
}
func Run(root string) error {
	a, err := New(root)
	if err != nil {
		return err
	}
	return a.Run()
}

// Update marshals worker results onto the main thread, also while hidden.
func (a *App) routeChanged() {
	if a.routeRevision != nil {
		a.routeRevision.Set(a.routeRevision.Peek() + 1)
	}
}

func (a *App) invalidatePage() {
	if a.pageRevision != nil {
		a.pageRevision.Set(a.pageRevision.Peek() + 1)
	}
}
func (a *App) exitProgressSignal() *ui.Signal[bool] {
	if a.exitProgress == nil {
		a.exitProgress = ui.NewSignal(false)
	}
	return a.exitProgress
}

func (a *App) Update(fn func()) {
	mygo.RunOnMain(func() {
		fn()
		if a.pageRevision != nil {
			a.pageRevision.Set(a.pageRevision.Peek() + 1)
		}
		if a.Window != nil {
			a.Window.Invalidate()
		}
	})
}

// RefreshPage reruns only the selected page subtree after a local UI event.
func (a *App) RefreshPage() {
	if a.pageRevision != nil {
		a.pageRevision.Set(a.pageRevision.Peek() + 1)
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}
func (a *App) SelectGame(code string) {
	a.wikiGame = ""
	if a.reminders != nil && a.reminders.show {
		a.closeReminderCenter()
	}
	if a.game(code) == nil {
		return
	}
	// Sidebar selection always opens game details, never a shared subpage.
	if s := accountUIs[a]; s != nil && s.show {
		a.closeAccount()
	}
	a.closePlaytime()
	if a.backupPage != nil && !a.backupPage.busy {
		a.backupPage.show = false
		if a.backupOpenSignal != nil {
			a.backupOpenSignal.Set(false)
		}
	}
	a.diagnostic = nil
	a.shaderGame = ""
	a.screenshotGame = ""
	a.SelectedCode = code
	a.routeChanged()
	if a.selectedSignal != nil {
		a.selectedSignal.Set(code)
	}
	a.page(code)
	if a.OnSelect != nil {
		a.OnSelect(code)
	}
	if a.running {
		p := a.page(code)
		if p.Release == nil && !p.Querying {
			a.start(code, "availability", "")
		}
		if !p.Busy && !p.Reading {
			a.start(code, "install-status", "")
		}
	}
}
func (a *App) show() {
	if a.Window != nil {
		a.Window.Show()
		a.Window.Restore()
		a.Window.Focus()
	}
}
func (a *App) Run() error {
	var err error
	_ = systemFont()
	mygo.App.SetName("Hoyo Center")
	mygo.App.SetPath(mygo.PathCache, apppaths.Root())
	mygo.App.SetPath(mygo.PathLogs, apppaths.Path("logs"))
	mygo.App.SetPath(mygo.PathTemp, apppaths.Path("tmp"))
	if err := os.MkdirAll(apppaths.Path("tmp"), 0700); err != nil {
		return err
	}
	// Roots are independent instances, while repeated launches of one root reopen it.
	hash := sha256.Sum256([]byte(a.Root))
	mygo.App.SetPath(mygo.PathUserData, filepath.Join(apppaths.Root(), "instances", fmt.Sprintf("%x", hash[:8])))
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.OnSecondInstance(func(_ []string, _ string) { a.show() })
	mygo.App.OnActivate(func(_ bool) { a.show() })
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if !e.SessionEnding && a.hasTasks() && !a.exiting {
			e.PreventDefault()
			a.exitConfirm = true
			if a.exitSignal != nil {
				a.exitSignal.Set(true)
			}
			a.show()
			if a.Window != nil {
				a.Window.Invalidate()
			}
			return
		}
		a.quitting = true
		a.cancel()
	})
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.WhenReady(func() {
		a.running = true
		a.systemDark = mygo.Theme.IsDark()
		a.Window = mygo.NewWindow(mygo.WindowOptions{Title: "Hoyo Center", TitleBarStyle: mygo.TitleBarHidden, Width: 1120, Height: 800, MinWidth: 1000, MinHeight: 740, Content: ui.View(a.View)})
		_ = a.Window.SetIcon(assetBytes("app/miyoushe.png"))
		a.Window.OnClose(func(e *mygo.CloseEvent) {
			if !a.quitting {
				e.PreventDefault()
				if a.tray != nil {
					a.Window.Hide()
				} else {
					a.page(a.SelectedCode).Status = "系统托盘暂不可用，请使用最小化保持后台运行。"
					a.Window.Minimize()
				}
			}
		})
		menu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: "打开 Hoyo Center", Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
			{ID: "status", Label: "后台任务就绪", Disabled: true}, mygo.Separator(),
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		})
		a.tray, err = mygo.NewTray(mygo.TrayOptions{ID: "hoyo-center", Icon: assetBytes("app/miyoushe.png"), ToolTip: "Hoyo Center · 后台就绪", Menu: menu})
		if err != nil {
			a.startupError = "系统托盘暂不可用；关闭窗口时将最小化，后台任务不受影响。"
		}
		if a.tray != nil {
			a.tray.OnClick(a.show)
		}
		mygo.Theme.OnUpdated(func() {
			a.systemAppearanceChanged(mygo.Theme.IsDark())
		})
		if a.OnReady != nil {
			a.OnReady()
		}
		a.loadGames()
	})
	err = mygo.App.Run()
	a.running = false
	a.cancel()
	return err
}
func (a *App) hasTasks() bool {
	if a.backupPage != nil && a.backupPage.busy {
		return true
	}
	for _, p := range a.shaderPages {
		if p.busy || p.picking {
			return true
		}
	}
	for _, p := range a.pages {
		if p.Busy || p.Reading || p.Querying || p.Picking {
			return true
		}
	}
	return false
}
func (a *App) exitSafely() {
	if a.exiting {
		return
	}
	a.exiting = true
	a.exitProgressSignal().Set(true)
	a.cancel()
	go func() { a.tasks.Wait(); a.Update(func() { mygo.App.Quit() }) }()
}
func (a *App) loadGames() {
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		var games []updater.Game
		var notices []event
		err := a.Engine.Run(a.ctx, updater.Command{Operation: "list"}, func(e updater.Event) {
			v := decodeEvent(e)
			if v.Kind == "games" {
				games = v.Games
			}
			if v.Kind == "completion" {
				notices = append(notices, v)
			}
		})
		a.Update(func() {
			if err != nil {
				a.startupError = "无法读取游戏列表，请检查应用目录与配置。"
				return
			}
			a.Games = games
			if a.gamesRevision != nil {
				a.gamesRevision.Set(a.gamesRevision.Peek() + 1)
			}
			for _, e := range notices {
				if e.UserMessage != "" {
					if yes(e.OK) {
						a.completed(a.page(e.Code), e.UserMessage)
					} else {
						a.page(e.Code).Status = e.UserMessage
					}
				}
			}
			if len(games) > 0 {
				a.SelectGame(games[0].Code)
			}
		})
	}()
}

// Notify reports user-facing task status; technical errors never enter notifications.
func (a *App) Notify(code, message string) {
	if !a.running {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "task/" + code, Title: "Hoyo Center", Body: message, Image: assetBytes("app/miyoushe.png")})
	n.OnClick(func() { a.SelectGame(code); a.show(); n.Close() })
	go func() { _ = n.Show() }()
}
func (a *App) start(code, op, path string) {
	if !a.running {
		return
	}
	p := a.page(code)
	if op == "availability" && p.Querying {
		p.Refresh = true
		return
	}
	if !a.can(code, op) || a.exiting {
		return
	}
	if (op == "apply" || op == "predownload" || op == "repair-apply" || op == "install-apply" || op == "install-retry") && p.Confirm != op {
		return
	}
	cmd := updater.Command{Operation: op, Code: code, Path: path}
	plan := p.Plan
	if op == "install-apply" || op == "install-retry" {
		cmd.PlanID = plan.ID
		cmd.PlanDigest = plan.Digest
	}
	epoch := p.Epoch
	if op == "availability" {
		p.Release = nil
		p.Predownload = nil
		p.Querying = true
		p.QueryEpoch = epoch
	} else if op == "install-preview" || op == "install-status" {
		p.Reading = true
		if p.Confirm == "install-apply" || p.Confirm == "install-retry" {
			p.Confirm = ""
		}
	} else {
		p.Busy = true
		p.Active = op
		p.Progress = nil
		p.Completion = ""
		p.Confirm = ""
	}
	if op == "install-preview" {
		p.Plan = nil
		p.Confirm = ""
		p.Retry = ""
		p.InstallState = ""
	}
	if op == "repair-check" || op == "apply" || op == "set-path" {
		p.RepairReady = false
		p.RepairSummary = ""
	}
	if op != "availability" || (!p.Busy && p.Completion == "" && p.RepairSummary == "") {
		p.Status = operationStatus(op)
	}
	targetVersion := ""
	if p.Release != nil {
		targetVersion = p.Release.Version
	}
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		var mu sync.Mutex
		var pending []event
		done := make(chan error, 1)
		go func() {
			done <- a.Engine.Run(a.ctx, cmd, func(e updater.Event) {
				v := decodeEvent(e)
				mu.Lock()
				if v.Kind == "progress" && len(pending) > 0 && pending[len(pending)-1].Kind == "progress" && pending[len(pending)-1].Phase == v.Phase {
					pending[len(pending)-1] = v
				} else {
					pending = append(pending, v)
				}
				mu.Unlock()
			})
		}()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		terminals := []event{}
		drain := func() {
			mu.Lock()
			batch := pending
			pending = nil
			mu.Unlock()
			if len(batch) == 0 {
				return
			}
			a.Update(func() {
				for _, e := range batch {
					switch e.Kind {
					case "progress":
						if op != "availability" {
							p.Progress = mergeProgress(p.Progress, progressFrom(e))
						}
					case "availability":
						if p.Epoch == epoch {
							a.acceptAvailability(p, e)
						}
					default:
						terminals = append(terminals, e)
					}
				}
			})
		}
		for {
			select {
			case <-ticker.C:
				drain()
			case err := <-done:
				drain()
				a.Update(func() { a.finish(code, op, plan, epoch, targetVersion, terminals, err) })
				return
			}
		}
	}()
}
func operationStatus(op string) string {
	switch op {
	case "availability":
		return "正在检查正式版本、预下载与缓存…"
	case "check", "precheck":
		return "正在准备资源清单，不会修改游戏…"
	case "apply":
		return "正在后台安装更新，优先复用缓存；可切换游戏…"
	case "predownload":
		return "正在预下载，只保存缓存，不影响当前游戏…"
	case "set-path":
		return "正在识别所选文件夹中的游戏…"
	case "repair-check":
		return "正在校验游戏文件，不修改游戏；可切换游戏…"
	case "repair-apply":
		return "正在修复缺失或损坏文件，不升级游戏…"
	case "install-apply", "install-retry":
		return "正在后台安装；完成登记后才算成功。可切换游戏。"
	default:
		return "正在读取安装预览 / 恢复状态，不会下载或安装…"
	}
}
func (a *App) choosePath(code string) {
	if !a.canPath(code) || !a.running {
		return
	}
	p := a.page(code)
	p.Picking = true
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "选择已有游戏文件夹或新安装的父文件夹", Directory: true})
		a.Update(func() {
			p.Picking = false
			if err != nil {
				p.Status = "无法打开目录选择器，请检查桌面文件选择服务后重试。"
			} else if len(paths) > 0 && !a.exiting {
				a.start(code, "set-path", paths[0])
			}
		})
	}()
}
