package desktop

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/busyoGG/hoyo-center/internal/apppaths"
	photos "github.com/busyoGG/hoyo-center/internal/screenshots"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const screenshotPageSize = 30

type screenshotUI struct {
	dir               string
	manual, busy      bool
	err               string
	files             []photos.File
	thumbs            map[string]*ui.Bitmap
	page              int
	scroll            *ui.ScrollState
	request           int
	resolved          bool
	gridViewportWidth float32
	viewer            *screenshotViewer
	revision          *ui.Signal[int]
	thumbKeys         map[string]string
}

func (s *screenshotUI) changed() {
	s.revision.Set(s.revision.Peek() + 1)
}

func screenshotSettingsPath() string { return filepath.Join(apppaths.Config(), "screenshots.json") }
func (a *App) screenshotState(code string) *screenshotUI {
	if a.screenshots == nil {
		a.screenshots = map[string]*screenshotUI{}
	}
	if a.screenshots[code] == nil {
		a.screenshots[code] = &screenshotUI{thumbs: map[string]*ui.Bitmap{}, thumbKeys: map[string]string{}, revision: ui.NewSignal(0)}
	}
	return a.screenshots[code]
}
func (a *App) openScreenshots(code string) {
	a.wikiGame = ""
	if a.reminders != nil {
		a.reminders.show = false
	}
	a.closePlaytime()
	a.shaderGame = ""
	a.screenshotGame = code
	a.routeChanged()
	if s := accountUIs[a]; s != nil {
		s.show = false
	}
	state := a.screenshotState(code)
	if state.viewer != nil {
		state.viewer.closed = true
		state.viewer = nil
	}
	a.refreshScreenshots(code, 0)
}
func (a *App) refreshScreenshots(code string, page int) {
	s := a.screenshotState(code)
	s.request++
	request := s.request
	s.busy = true
	s.err = ""
	s.changed()
	resetDesktopScroll(&s.scroll)
	install := ""
	if g := a.game(code); g != nil {
		install = g.Dir
	}

	remembered, resolved, rememberedManual := s.dir, s.resolved, s.manual
	cached, keys := s.thumbs, s.thumbKeys
	go func() {
		dir := remembered
		manual := rememberedManual
		var err error
		if !resolved {
			var settings photos.Settings
			settings, err = photos.Load(screenshotSettingsPath())
			if err == nil {
				dir, manual, err = photos.Resolve(code, install, settings)
			}
			if err == nil && dir != "" && !manual {
				err = photos.SetDirectory(screenshotSettingsPath(), code, dir)
			}
		}
		var files []photos.File
		if err == nil && dir != "" {
			files, err = photos.List(dir)
		}
		if page*screenshotPageSize >= len(files) {
			page = 0
		}
		thumbs := map[string]*ui.Bitmap{}
		nextKeys := map[string]string{}
		if err == nil {
			// Two decoders at most: don't compete with the UI with 30 full PNGs.
			var mu sync.Mutex
			jobs := make(chan photos.File)
			var workers sync.WaitGroup
			for n := 0; n < 2; n++ {
				workers.Add(1)
				go func() {
					defer workers.Done()
					for file := range jobs {
						key := fmt.Sprintf("%d/%d", file.Size, file.Modified.UnixNano())
						bitmap, hit := cached[file.Path]
						if !hit || keys[file.Path] != key {
							b, e := os.ReadFile(file.Path)
							if e == nil {
								bitmap, _ = ui.DecodeBitmapScaled(b, 640)
							}
						}
						mu.Lock()
						thumbs[file.Path] = bitmap
						nextKeys[file.Path] = key
						mu.Unlock()
					}
				}()
			}
			for i := page * screenshotPageSize; i < len(files) && i < (page+1)*screenshotPageSize; i++ {
				jobs <- files[i]
			}
			close(jobs)
			workers.Wait()
		}
		a.Update(func() {
			if s.request != request {
				return
			}
			s.busy = false
			s.dir = dir
			s.manual = manual
			s.resolved = err == nil || dir != ""
			s.page = page
			s.files = files
			s.thumbs = thumbs
			s.thumbKeys = nextKeys
			if err != nil {
				s.err = "无法读取截图目录：" + err.Error()
			}
			s.changed()
		})
	}()
}
func (a *App) chooseScreenshots(code string, automatic bool) {
	s := a.screenshotState(code)
	initial := s.dir
	go func() {
		dir := ""
		if !automatic {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "选择游戏截图目录", Directory: true, DefaultPath: initial})
			if err != nil {
				a.Update(func() {
					s.err = err.Error()
					s.changed()
				})
				return
			}
			if len(paths) == 0 {
				return
			}
			dir = paths[0]
		}
		err := photos.SetDirectory(screenshotSettingsPath(), code, dir)
		a.Update(func() {
			if err != nil {
				s.err = "保存目录失败：" + err.Error()
				s.changed()
				return
			}
			s.resolved = !automatic
			s.dir = dir
			s.manual = !automatic
			a.refreshScreenshots(code, 0)
		})
	}()
}
func (a *App) renderScreenshots(code string) bool {
	if a.screenshotGame != code {
		return false
	}
	s := a.screenshotState(code)
	ui.Show(func() bool { _ = s.revision.Get(); return s.viewer != nil }, func() { s.viewer.view() })
	ui.Show(func() bool { _ = s.revision.Get(); return s.viewer == nil }, func() {
		desktopScroll(&s.scroll).Key("screenshots").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(18)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				featureButton("‹ 返回详情").OnClick(func() { a.screenshotGame = ""; a.routeChanged(); s.revision.Set(s.revision.Peek() + 1) })
				ui.Text("游戏截图").Style(style.FontSize(24), style.FontWeight(style.Bold))
				ui.Text(func() string { _ = s.revision.Get(); return fmt.Sprintf("%d 张", len(s.files)) }).Style(style.TextColor(style.Palette.TextMuted))
			})
			ui.Text("查看游戏里的精彩瞬间").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			gachaPanel(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10)).Children(func() {
					featureButton("选择目录…").OnClick(func() {
						a.chooseScreenshots(code, false)
					})
					featureButton("自动识别").Disabled(func() bool { _ = s.revision.Get(); return s.busy }).OnClick(func() {
						a.chooseScreenshots(code, true)
					})
					featureButton("刷新截图").Disabled(func() bool { _ = s.revision.Get(); return s.busy }).OnClick(func() {
						a.refreshScreenshots(code, s.page)
					})
				})
				ui.Text(func() string {
					_ = s.revision.Get()
					if s.dir != "" {
						return "已记住目录 · " + s.dir
					}
					return "未识别到截图目录，请手动选择。"
				}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Show(func() bool { _ = s.revision.Get(); return s.busy }, func() { ui.Text("正在读取截图…") })
			ui.Show(func() bool { _ = s.revision.Get(); return !s.busy && s.err != "" }, func() { ui.Text(s.err).Style(style.TextColor(style.Hex("#e57474"))) })
			ui.Dynamic(func() {
				_ = s.revision.Get()
				if s.busy || s.err != "" {
					return
				}
				if len(s.files) == 0 {
					gachaEmpty("暂无截图 · 支持 PNG、JPEG、WebP、BMP 和 GIF")
					return
				}
				screenshotGrid(&s.gridViewportWidth).Children(func() {
					for i := s.page * screenshotPageSize; i < len(s.files) && i < (s.page+1)*screenshotPageSize; i++ {
						file := s.files[i]
						ui.Column().Key(file.Path).Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(9), style.Radius(16), style.Gap(8), style.Background(a.themeColor(0x162234))).Label("预览 " + file.Name).
							OnClick(func() { a.openScreenshotViewer(code, file.Path); s.changed() }).Children(func() {
							screenshotThumbnail(s.thumbs[file.Path], a.themeColor(0x162234))
							ui.Text(file.Name).Style(style.FontSize(12), style.SingleLine(true))
							ui.Text(file.Modified.Format("2006-01-02 15:04")+" · "+formatBytes(float64(file.Size))).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						})
					}
				})
			})
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				featureButton("上一页").Disabled(func() bool { _ = s.revision.Get(); return s.busy || s.page == 0 }).OnClick(func() {
					a.refreshScreenshots(code, s.page-1)
				})
				ui.Text(func() string {
					_ = s.revision.Get()
					return fmt.Sprintf("%d / %d 页", s.page+1, (len(s.files)+screenshotPageSize-1)/screenshotPageSize)
				}).Style(style.FontSize(12))
				featureButton("下一页").Disabled(func() bool { _ = s.revision.Get(); return s.busy || (s.page+1)*screenshotPageSize >= len(s.files) }).OnClick(func() {
					a.refreshScreenshots(code, s.page+1)
				})
			})
		})
	})
	return true
}

type screenshotViewer struct {
	a                      *App
	code, path             string
	win                    *mygo.Window
	bitmap                 *ui.Bitmap
	err, status            string
	zoom, panX, panY       float32
	dragging, busy, closed bool
	lastX, lastY           float32
	box                    ui.Rect
	revision               *ui.Signal[int]
}

func (v *screenshotViewer) invalidate() {
	if state := v.a.screenshotState(v.code); state.revision != nil {
		state.revision.Set(state.revision.Peek() + 1)
	}
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
	if v.win != nil {
		v.win.Invalidate()
	} else if v.a.Window != nil {
		v.a.Window.Invalidate()
	}
}
func (a *App) openScreenshotViewer(code, path string) {
	state := a.screenshotState(code)
	if state.viewer != nil {
		state.viewer.closed = true
	}
	v := &screenshotViewer{a: a, code: code, path: path, zoom: 1, status: "正在加载原图…"}
	state.viewer = v
	if !a.running {
		return
	}
	go func() {
		data, err := os.ReadFile(path)
		var bitmap *ui.Bitmap
		if err == nil {
			bitmap, err = ui.DecodeBitmap(data)
		}
		a.Update(func() {
			if v.closed || state.viewer != v {
				return
			}
			v.bitmap = bitmap
			v.status = ""
			if err != nil {
				v.err = "无法打开图片：" + err.Error()
			}
			v.invalidate()
		})
	}()
}
func (v *screenshotViewer) reset() { v.zoom = 1; v.panX = 0; v.panY = 0; v.dragging = false }
func (v *screenshotViewer) scaleAt(factor, x, y float32) {
	old := v.zoom
	v.zoom = max(float32(.1), min(float32(20), old*factor))
	ratio := v.zoom / old
	cx := v.box.X + v.box.W/2
	cy := v.box.Y + v.box.H/2
	v.panX = (v.panX-(x-cx))*ratio + (x - cx)
	v.panY = (v.panY-(y-cy))*ratio + (y - cy)
}
func (v *screenshotViewer) pointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 0 {
			v.dragging = true
			v.lastX, v.lastY = ev.X, ev.Y
		}
	case ui.PointerMove:
		if v.dragging {
			v.panX += ev.X - v.lastX
			v.panY += ev.Y - v.lastY
			v.lastX, v.lastY = ev.X, ev.Y
			v.invalidate()
		}
	case ui.PointerRelease, ui.PointerCancel:
		v.dragging = false
	}
}
func (v *screenshotViewer) view() {
	v.a.colors()
	revision := ui.NewSignal(0)
	v.revision = revision
	ui.OnCleanup(func() {
		if v.revision == revision {
			v.revision = nil
		}
	})

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(18), style.Gap(12), style.Background(style.Palette.Background)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
			if v.win == nil {
				featureButton("‹ 返回截图").Disabled(func() bool { _ = revision.Get(); return v.busy }).OnClick(func() {
					v.closed = true
					state := v.a.screenshotState(v.code)
					state.viewer = nil
					state.changed()
					v.invalidate()
				})
			}
			ui.Text(filepath.Base(v.path)).Style(style.FontSize(15), style.FontWeight(style.Bold), style.Grow(1), style.SingleLine(true))
			featureButton("−").OnClick(func() {
				v.scaleAt(.8, v.box.X+v.box.W/2, v.box.Y+v.box.H/2)
				v.invalidate()
			})
			ui.Text(func() string { _ = revision.Get(); return fmt.Sprintf("%.0f%%", v.zoom*100) }).Style(style.FontSize(12))
			featureButton("＋").OnClick(func() {
				v.scaleAt(1.25, v.box.X+v.box.W/2, v.box.Y+v.box.H/2)
				v.invalidate()
			})
			featureButton("适应窗口").OnClick(func() {
				v.reset()
				v.invalidate()
			})
			featureButton("复制图片").Disabled(func() bool { _ = revision.Get(); return v.busy || v.bitmap == nil }).OnClick(func() {
				v.action("copy")
			})
			featureButton("另存为…").Disabled(func() bool { _ = revision.Get(); return v.busy || v.bitmap == nil }).OnClick(func() {
				v.action("save")
			})
			featureButton("删除…").Disabled(func() bool { _ = revision.Get(); return v.busy }).OnClick(func() {
				v.action("delete")
			})
		})
		canvas := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(240), style.Radius(18), style.Background(v.a.themeColor(0x0c1220))).Label("截图画布").OnPointer(v.pointer).OnPinch(func(ev ui.Pinch) { v.scaleAt(ev.Scale, ev.X+v.box.X, ev.Y+v.box.Y); v.invalidate() }).OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY != 0 {
				v.scaleAt(float32(math.Exp(float64(-ev.DY)*.002)), ev.X+v.box.X, ev.Y+v.box.Y)
				v.invalidate()
			}
			return true
		}).Draw(func(p *ui.Painter, r ui.Rect) {
			v.box = r
			if v.bitmap == nil {
				return
			}
			w, h := v.bitmap.Size()
			fit := min(r.W/float32(w), r.H/float32(h))
			iw, ih := float32(w)*fit*v.zoom, float32(h)*fit*v.zoom
			p.Clip(r, 0, func() {
				p.Image(v.bitmap, ui.Rect{X: r.X + (r.W-iw)/2 + v.panX, Y: r.Y + (r.H-ih)/2 + v.panY, W: iw, H: ih}, ui.Contain)
			})
			screenshotCornerCover(p, r, 18, style.Palette.Background)
		})
		ui.Effect(func() { _ = revision.Get(); canvas.Repaint() })
		ui.Text(func() string {
			_ = revision.Get()
			label := "滚轮缩放 · 拖动平移 · 适应窗口重置视图"
			if v.bitmap != nil {
				w, h := v.bitmap.Size()
				label = fmt.Sprintf("%d × %d  ·  %s", w, h, label)
			}
			return label
		}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Show(func() bool { _ = revision.Get(); return v.status != "" }, func() { ui.Text(func() string { _ = revision.Get(); return v.status }).Style(style.FontSize(12)) })
		ui.Show(func() bool { _ = revision.Get(); return v.err != "" }, func() {
			ui.Text(func() string { _ = revision.Get(); return v.err }).Style(style.FontSize(12), style.TextColor(style.Hex("#e57474")))
		})
	})
}
func (v *screenshotViewer) confirm(title, message string) bool {
	result, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: v.parent(), Type: mygo.MessageQuestion, Title: title, Message: message, Buttons: []string{"取消", "确认"}, DefaultButton: 0, CancelButton: 0})
	return err == nil && result.Button == 1
}
func (v *screenshotViewer) action(kind string) {
	v.busy = true
	v.err = ""
	v.status = ""
	v.invalidate()
	go func() {
		var err error
		status := ""
		deleted := false
		switch kind {
		case "copy":
			var b []byte
			b, err = photos.PNG(v.path)
			if err == nil {
				err = mygo.Clipboard.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, b))))
				if err == nil {
					status = "图片已复制，可粘贴到支持图片的应用"
				}
			}
		case "save":
			var target string
			target, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: v.parent(), Title: "截图另存为", DefaultPath: filepath.Base(v.path), Filters: []mygo.FileFilter{{Name: "原始图片", Extensions: []string{strings.TrimPrefix(filepath.Ext(v.path), ".")}}}})
			if err == nil && target != "" {
				if filepath.Ext(target) == "" {
					target += filepath.Ext(v.path)
				}
				var saved bool
				saved, err = saveScreenshot(v.path, target, func() bool { return v.confirm("覆盖文件？", "目标文件已存在，确认覆盖？") })
				if saved {
					status = "图片已另存为：" + target
				}
			}
		case "delete":
			deleted, err = deleteScreenshot(v.path, func() bool {
				return v.confirm("删除截图？", "将「"+filepath.Base(v.path)+"」移入系统回收站，可从回收站恢复。")
			}, mygo.Shell.TrashItem)
		}
		mygo.RunOnMain(func() {
			v.busy = false
			if deleted {
				v.closed = true
				v.a.screenshotState(v.code).viewer = nil
				v.a.refreshScreenshots(v.code, 0)
				if v.win != nil {
					v.win.Close()
				}
				return
			}
			if v.closed {
				return
			}
			v.status = status
			if err != nil {
				v.err = err.Error()
			}
			v.invalidate()
		})
	}()
}

func (v *screenshotViewer) parent() *mygo.Window {
	if v.win != nil {
		return v.win
	}
	return v.a.Window
}
