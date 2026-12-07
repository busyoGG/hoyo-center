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
	scroll            ui.ScrollState
	request           int
	resolved          bool
	gridViewportWidth float32
	viewer            *screenshotViewer
	thumbKeys         map[string]string
}

func screenshotSettingsPath() string { return filepath.Join(apppaths.Config(), "screenshots.json") }
func (a *App) screenshotState(code string) *screenshotUI {
	if a.screenshots == nil {
		a.screenshots = map[string]*screenshotUI{}
	}
	if a.screenshots[code] == nil {
		a.screenshots[code] = &screenshotUI{thumbs: map[string]*ui.Bitmap{}, thumbKeys: map[string]string{}}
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
	s.scroll = ui.ScrollState{}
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
				a.Update(func() { s.err = err.Error() })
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
				return
			}
			s.resolved = !automatic
			s.dir = dir
			s.manual = !automatic
			a.refreshScreenshots(code, 0)
		})
	}()
}
func (a *App) renderScreenshots(c *ui.Context, code string) bool {
	if a.screenshotGame != code {
		return false
	}
	s := a.screenshotState(code)
	if s.viewer != nil {
		s.viewer.view(c)
		return true
	}
	desktopScroll(c.Key("screenshots/"+code), &s.scroll).Fill().Padding(24).Gap(18).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if featureButton(c, "‹ 返回详情").Clicked() {
				a.screenshotGame = ""
			}
			ui.Text(c, "游戏截图").FontSize(24).Bold()
			ui.Text(c, fmt.Sprintf("%d 张", len(s.files))).TextColor(c.Theme().TextMuted)
		})
		ui.Text(c, "查看游戏里的精彩瞬间").FontSize(13).TextColor(c.Theme().TextMuted)
		gachaPanel(c, func() {
			ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
				if featureButton(c, "选择目录…").Clicked() {
					a.chooseScreenshots(code, false)
				}
				if featureButton(c, "自动识别").Disabled(s.busy).Clicked() {
					a.chooseScreenshots(code, true)
				}
				if featureButton(c, "刷新截图").Disabled(s.busy).Clicked() {
					a.refreshScreenshots(code, s.page)
				}
			})
			label := "未识别到截图目录，请手动选择。"
			if s.dir != "" {
				label = "已记住目录 · " + s.dir

			}
			ui.Text(c, label).FontSize(12).Wrap().TextColor(c.Theme().TextMuted)
		})
		if s.busy {
			ui.Text(c, "正在读取截图…")
			return
		}
		if s.err != "" {
			ui.Text(c, s.err).Wrap().TextColor(ui.Hex("#e57474"))
			return
		}
		if len(s.files) == 0 {
			gachaEmpty(c, "暂无截图 · 支持 PNG、JPEG、WebP、BMP 和 GIF")
			return
		}
		screenshotGrid(c, &s.gridViewportWidth).Children(func() {
			for i := s.page * screenshotPageSize; i < len(s.files) && i < (s.page+1)*screenshotPageSize; i++ {
				file := s.files[i]

				ui.Column(c.Key(file.Path)).FillWidth().MinWidth(0).Padding(9).Radius(16).Gap(8).
					Background(swatch(c.Theme().Dark, 0x162234)).Label("预览 " + file.Name).
					OnClick(func() { a.openScreenshotViewer(code, file.Path) }).Children(func() {
					screenshotThumbnail(c, s.thumbs[file.Path], swatch(c.Theme().Dark, 0x162234))
					ui.Text(c, file.Name).FontSize(12).SingleLine()
					ui.Text(c, file.Modified.Format("2006-01-02 15:04")+" · "+formatBytes(float64(file.Size))).FontSize(11).TextColor(c.Theme().TextMuted)
				})
			}
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if featureButton(c, "上一页").Disabled(s.page == 0).Clicked() {
				a.refreshScreenshots(code, s.page-1)
			}
			ui.Text(c, fmt.Sprintf("%d / %d 页", s.page+1, (len(s.files)+screenshotPageSize-1)/screenshotPageSize)).FontSize(12)
			if featureButton(c, "下一页").Disabled((s.page+1)*screenshotPageSize >= len(s.files)).Clicked() {
				a.refreshScreenshots(code, s.page+1)
			}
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
}

func (v *screenshotViewer) invalidate() {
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
func (v *screenshotViewer) input(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputZoom:
		v.scaleAt(ev.Scale, ev.X+v.box.X, ev.Y+v.box.Y)
		return true
	case ui.InputScroll:
		if ev.DY != 0 {
			v.scaleAt(float32(math.Exp(float64(-ev.DY)*.002)), ev.X+v.box.X, ev.Y+v.box.Y)
		}
		return true
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		v.dragging = true
		v.lastX = ev.X
		v.lastY = ev.Y
		return true
	case ui.InputPointerMove:
		if !v.dragging {
			return false
		}
		v.panX += ev.X - v.lastX
		v.panY += ev.Y - v.lastY
		v.lastX = ev.X
		v.lastY = ev.Y
		return true
	case ui.InputPointerUp:
		v.dragging = false
		return true
	}
	return false
}
func (v *screenshotViewer) view(c *ui.Context) {
	v.a.colors(c)

	ui.Column(c).Fill().Padding(18).Gap(12).Background(c.Theme().Background).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			if v.win == nil {
				if featureButton(c, "‹ 返回截图").Disabled(v.busy).Clicked() {
					v.closed = true
					v.a.screenshotState(v.code).viewer = nil
				}
			}
			ui.Text(c, filepath.Base(v.path)).FontSize(15).Bold().Grow(1).SingleLine()
			if featureButton(c, "−").Clicked() {
				v.scaleAt(.8, v.box.X+v.box.W/2, v.box.Y+v.box.H/2)
			}
			ui.Text(c, fmt.Sprintf("%.0f%%", v.zoom*100)).FontSize(12)
			if featureButton(c, "＋").Clicked() {
				v.scaleAt(1.25, v.box.X+v.box.W/2, v.box.Y+v.box.H/2)
			}
			if featureButton(c, "适应窗口").Clicked() {
				v.reset()
			}
			if featureButton(c, "复制图片").Disabled(v.busy || v.bitmap == nil).Clicked() {
				v.action("copy")
			}
			if featureButton(c, "另存为…").Disabled(v.busy || v.bitmap == nil).Clicked() {
				v.action("save")
			}
			if featureButton(c, "删除…").Disabled(v.busy).Clicked() {
				v.action("delete")
			}
		})
		ui.Box(c).FillWidth().Grow(1).MinHeight(240).Radius(18).Background(swatch(c.Theme().Dark, 0x0c1220)).Label("截图画布").HandleInput(v.input).Draw(func(p *ui.Painter, r ui.Rect) {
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
			screenshotCornerCover(p, r, 18, c.Theme().Background)
		})
		label := "滚轮缩放 · 拖动平移 · 适应窗口重置视图"
		if v.bitmap != nil {
			w, h := v.bitmap.Size()
			label = fmt.Sprintf("%d × %d  ·  %s", w, h, label)
		}
		ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted)
		if v.status != "" {
			ui.Text(c, v.status).FontSize(12).Wrap()
		}
		if v.err != "" {
			ui.Text(c, v.err).FontSize(12).Wrap().TextColor(ui.Hex("#e57474"))
		}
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
