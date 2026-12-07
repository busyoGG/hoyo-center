package desktop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

type noteUI struct {
	action           accountAction
	identity         string
	snapshot         *account.Chronicle
	message          string
	verification     *account.VerificationRequired
	verificationBusy bool
}

func noteTitle(code string) string {
	return map[string]string{"hk4e": "实时便笺", "hkrpg": "开拓便笺", "nap": "绳网便笺", "bh3": "舰长便笺"}[code]
}
func (a *App) resetNotes(code string) {
	v := &a.accountState().game(code).notes
	v.action.stop()
	*v = noteUI{action: v.action}
}
func (a *App) selectNoteRole(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.notes
	r, ok := g.role()
	aid := chronicleAccountID(s, code)
	identity := ""
	if ok && aid != "" {
		identity = aid + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
	}
	if v.identity == identity {
		return
	}
	a.resetNotes(code)
	v = &g.notes
	v.identity = identity
	if identity == "" {
		return
	}
	snap, err := a.chronicleStore().Load(aid, r, "notes", false)
	if err == nil {
		v.snapshot = snap
	} else if !errors.Is(err, account.ErrNotFound) {
		v.message = "本机便笺缓存无法读取，请手动刷新。"
	}
}
func (a *App) refreshNotes(code string) { a.refreshNotesWithContext(code, a.accountContext()) }
func (a *App) refreshNotesWithContext(code string, parent context.Context) {
	a.selectNoteRole(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.notes
	r, ok := g.role()
	client, available := s.client.(chronicleClient)
	if !ok || !available || v.identity == "" || v.action.busy || s.authBlocked() {
		return
	}
	identity, aid := v.identity, chronicleAccountID(s, code)
	web, session := s.web, s.session
	ctx, gen := v.action.begin(parent)
	v.message = "正在读取官方便笺…"
	go func() {
		snap, err := client.FetchChronicle(ctx, web, session, r, "notes", false)
		a.Update(func() { a.acceptNotes(code, identity, aid, r, gen, snap, err) })
	}()
}
func (a *App) acceptNotes(code, identity, aid string, r account.Role, gen uint64, snap *account.Chronicle, err error) {
	s := a.accountState()
	g := s.game(code)
	v := &g.notes
	if !v.action.accepts(gen) {
		return
	}
	v.action.stop()
	defer a.continueAccountSync(code)
	current, ok := g.role()
	if !ok || v.identity != identity || chronicleAccountID(s, code) != aid || current.GameBiz != r.GameBiz || current.GameUID != r.GameUID || current.Region != r.Region {
		return
	}
	v.verificationBusy = false
	v.verification = nil
	if err != nil {
		errors.As(err, &v.verification)
		a.detailRefreshResult(code, "notes", err)
		v.message = noteError(err) + " 已有便笺缓存保留；不会自动重试。"
		return
	}
	if snap == nil || snap.Section != "notes" || snap.Previous || snap.AccountID != aid || snap.Role.GameBiz != r.GameBiz || snap.Role.GameUID != r.GameUID || snap.Role.Region != r.Region {
		v.message = "返回角色与所选角色不符，未更新便笺。"
		return
	}
	v.snapshot = snap
	v.message = "已更新官方便笺。"
	if err := a.chronicleStore().Save(snap); err != nil {
		v.message = "已更新，但便笺缓存保存失败。"
	}
}
func (a *App) renderNotes(c *ui.Context, code string) {
	if noteTitle(code) == "" {
		return
	}
	s := a.accountState()
	g := s.game(code)
	a.selectNoteRole(code)
	v := &g.notes
	ui.Column(c).FillWidth().Gap(16).Padding(20, 22).Radius(20).Background(c.Theme().Surface).Children(func() {
		ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
			featureIcon(c, "note", 24, c.Theme().Accent)
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, noteTitle(code)).FontSize(18).Bold()
				ui.Text(c, "体力与日常进度").FontSize(11).TextColor(c.Theme().TextMuted)
			})
			if featureButton(c, "刷新便笺").Padding(8, 14).Radius(12).Background(c.Theme().Accent.Alpha(.10)).TextColor(c.Theme().Accent).Disabled(v.identity == "" || v.action.busy || s.authBlocked()).Clicked() {
				a.refreshNotes(code)
			}
		})
		if s.loading {
			ui.Text(c, "正在读取登录状态…").FontSize(12).TextColor(c.Theme().TextMuted)
			return
		}
		if chronicleAccountID(s, code) == "" {
			ui.Text(c, "登录米游社后，可查看体力、每日进度等官方便笺。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
			if featureButton(c, "登录米游社").Clicked() {
				a.openAccount(code)
			}
			return
		}
		if r, ok := g.role(); ok {
			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				ui.Text(c, r.Nickname+" · "+r.RegionName).FontSize(12).TextColor(c.Theme().TextMuted).Grow(1).Wrap()
				if featureButton(c, "切换角色").FontSize(11).Clicked() {
					a.openAccount(code)
				}
			})
		} else {
			ui.Text(c, "尚未加载该游戏角色。").FontSize(12).TextColor(c.Theme().TextMuted)
			if featureButton(c, "加载角色").Disabled(g.action.busy).Clicked() {
				a.loadAccountRoles(code)
			}
			return
		}
		if v.snapshot != nil {
			a.renderNoteEntries(c, v.snapshot.Notes)
			label := "快照更新于 " + time.Unix(v.snapshot.Updated, 0).Local().Format("01-02 15:04")
			if time.Since(time.Unix(v.snapshot.Updated, 0)) > 15*time.Minute {
				label += " · 已超过 15 分钟，请刷新"
			}
			ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
		} else if v.message == "" {
			ui.Text(c, "点击刷新读取官方便笺；尚未查询的数据不会显示为 0。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
		}
		if v.verification != nil {
			a.renderVerificationButton(c, code, true)
		}
		if v.message != "" {
			ui.Text(c, v.message).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
		}
		ui.Text(c, "米游社官方数据 · 只读查询").FontSize(10).TextColor(c.Theme().TextMuted).Wrap()
	})
}
func noteTone(c *ui.Context, label string) ui.Color {
	light, dark := "#3c6fb9", "#90b7f2"
	switch label {
	case "每日使命", "每日委托", "每日实训", "每日活跃", "刮刮卡":
		light, dark = "#247b69", "#7bd4bb"
	case "往世乐土", "记忆战场", "超弦空间", "量子奇点", "模拟宇宙积分", "差分宇宙周奖励", "历战余响剩余", "周本减半次数剩余":
		light, dark = "#926a2d", "#e4be7b"
	case "录像店", "洞天宝钱":
		light, dark = "#7962a4", "#bea6e2"
	}
	if c.Theme().Dark {
		return ui.Hex(dark)
	}
	return ui.Hex(light)
}
func noteProgress(c *ui.Context, value float32, color ui.Color) {
	value = max(float32(0), min(float32(1), value))
	ui.Box(c).FillWidth().Height(4).Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillPath(SuperellipsePath(r, 2), color.Alpha(.12))
		if value > 0 {
			r.W *= value
			p.FillPath(SuperellipsePath(r, 2), color.Alpha(.8))
		}
	})
}

const noteCardMinWidth float32 = 200
const noteCardGap float32 = 10
const noteCardHeight float32 = 192

func noteGridColumns(width float32, count int) int {
	return max(1, min(count, int((width+noteCardGap)/(noteCardMinWidth+noteCardGap))))
}

func (a *App) renderNoteEntries(c *ui.Context, entries []account.NoteEntry) {
	grid := ui.Grid(c.Key("note-entries-grid")).FillWidth().Gap(noteCardGap)
	width := grid.LayoutBounds().W
	windowWidth, _ := c.Size()
	viewportWidth := ui.Local(grid, "viewport-width", func() float32 { return 0 })
	if width <= 0 || *viewportWidth != windowWidth {
		*viewportWidth = windowWidth
		c.AnimationFrame()
	}
	grid.Columns(noteGridColumns(width, len(entries))).Children(func() {
		for _, entry := range entries {
			tone := noteTone(c, entry.Label)
			ui.Column(c.Key(entry.Label)).Label(entry.Label+" · 便笺卡片").FillWidth().MinWidth(0).Height(noteCardHeight).Gap(10).Padding(15, 16).Radius(16).Background(tone.Alpha(.045)).Border(1, tone.Alpha(.10)).Children(func() {
				ui.Row(c).FillWidth().Height(44).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(44, 44).Shrink(0).Radius(13).Background(tone.Alpha(.08)).Center().Children(func() { a.renderNoteIcon(c, entry.Label) })
					ui.Text(c, entry.Label).MinWidth(0).Grow(1).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
				})
				ui.Text(c, entry.Value).FillWidth().Grow(1).FontSize(23).Bold().TextColor(c.Theme().Text).Wrap()
				if entry.Current != nil && entry.Max != nil && *entry.Max > 0 {
					noteProgress(c, float32(*entry.Current)/float32(*entry.Max), tone)
				} else {
					ui.Box(c).Height(4)
				}
				// Reserve the same footer space even when no deadline/recovery is returned.
				ui.Column(c).FillWidth().Height(28).Gap(2).Children(func() {
					if entry.Deadline > 0 {
						ui.Text(c, "本期截止 "+time.Unix(entry.Deadline, 0).Local().Format("01-02 15:04")).FontSize(10).TextColor(c.Theme().TextMuted).Wrap()
					}
					if entry.RecoverySeconds != nil && *entry.RecoverySeconds > 0 {
						ui.Text(c, fmt.Sprintf("查询时距回满 %s", calendarRemaining(*entry.RecoverySeconds))).FontSize(10).TextColor(c.Theme().TextMuted).Wrap()
					}
				})
			})
		}
	})
}

func noteError(err error) string {
	var api *account.APIError
	if errors.As(err, &api) {
		switch api.Code {
		case 10035:
			return "官方要求安全验证（10035），请使用下方验证入口；已有数据不会冒充最新便笺。"
		case 10102:
			return "便笺未公开或未启用，请到米游社检查该角色的便笺设置。"
		}
	}
	return chronicleError(err)
}
