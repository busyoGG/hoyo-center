package desktop

import (
	"context"
	"errors"

	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type noteUI struct {
	action           accountAction
	revision         *ui.Signal[int]
	identity         string
	snapshot         *account.Chronicle
	message          string
	verification     *account.VerificationRequired
	verificationBusy bool
}

func (v *noteUI) changed() {
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
}

func (v *noteUI) revisionSignal() *ui.Signal[int] {
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	return v.revision
}

func noteTitle(code string) string {
	return map[string]string{"hk4e": "实时便笺", "hkrpg": "开拓便笺", "nap": "绳网便笺", "bh3": "舰长便笺"}[code]
}
func (a *App) resetNotes(code string) {
	v := &a.accountState().game(code).notes
	v.action.stop()
	*v = noteUI{action: v.action, revision: v.revision}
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
	v.changed()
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
	v.changed()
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
	defer v.changed()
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
func (a *App) renderNotes(code string) {
	if noteTitle(code) == "" {
		return
	}
	if a.appearanceRevision == nil {
		a.appearanceRevision = ui.NewSignal(0)
	}
	s := a.accountState()
	g := s.game(code)
	a.selectNoteRole(code)
	v := &g.notes
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(16), style.Padding(20, 22), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Wrap(true), style.Align(style.Center)).Children(func() {
			featureIcon("note", 24, style.Palette.Accent)
			ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
				ui.Text(noteTitle(code)).Style(style.FontSize(18), style.FontWeight(style.Bold))
				ui.Text("体力与日常进度").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
			featureButton("刷新便笺").Style(style.Padding(8, 14), style.Radius(12), style.Background(func() style.Color { _ = a.appearanceRevision.Get(); return style.Palette.Accent.Alpha(.10) }), style.TextColor(func() style.Color { _ = a.appearanceRevision.Get(); return style.Palette.Accent })).Disabled(func() bool { _ = s.revisionSignal().Get(); _ = v.revision.Get(); return v.identity == "" || v.action.busy || s.authBlocked() }).OnClick(func() {
				a.refreshNotes(code)
			})
		})
		ui.Dynamic(func() {
			_ = s.revision.Get()
			_ = v.revision.Get()
			if s.loading {
				ui.Text("正在读取登录状态…").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				return
			}
			if chronicleAccountID(s, code) == "" {
				ui.Text("登录米游社后，可查看体力、每日进度等官方便笺。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				featureButton("登录米游社").OnClick(func() {
					a.openAccount(code)
				})
				return
			}
			if r, ok := g.role(); ok {
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
					ui.Text(r.Nickname+" · "+r.RegionName).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1))
					featureButton("切换角色").Style(style.FontSize(11)).OnClick(func() {
						a.openAccount(code)
					})
				})
			} else {
				ui.Text("尚未加载该游戏角色。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				featureButton("加载角色").Disabled(func() bool { _ = g.revisionSignal().Get(); return g.action.busy }).OnClick(func() {
					a.loadAccountRoles(code)
				})
				return
			}
			if v.snapshot != nil {
				a.renderNoteEntries(v.snapshot.Notes)
				label := "快照更新于 " + time.Unix(v.snapshot.Updated, 0).Local().Format("01-02 15:04")
				if time.Since(time.Unix(v.snapshot.Updated, 0)) > 15*time.Minute {
					label += " · 已超过 15 分钟，请刷新"
				}
				ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			} else if v.message == "" {
				ui.Text("点击刷新读取官方便笺；尚未查询的数据不会显示为 0。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			if v.verification != nil {
				a.renderVerificationButton(code, true)
			}
			if v.message != "" {
				ui.Text(v.message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			ui.Text("米游社官方数据 · 只读查询").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		})
	})
}
func noteTone(label string) style.Color {
	return noteToneFor(ui.Current().Theme().Dark, label)
}

func noteToneFor(dark bool, label string) style.Color {
	lightTone, darkTone := "#3c6fb9", "#90b7f2"
	switch label {
	case "每日使命", "每日委托", "每日实训", "每日活跃", "刮刮卡":
		lightTone, darkTone = "#247b69", "#7bd4bb"
	case "往世乐土", "记忆战场", "超弦空间", "量子奇点", "模拟宇宙积分", "差分宇宙周奖励", "历战余响剩余", "周本减半次数剩余":
		lightTone, darkTone = "#926a2d", "#e4be7b"
	case "录像店", "洞天宝钱":
		lightTone, darkTone = "#7962a4", "#bea6e2"
	}
	if dark {
		return style.Hex(darkTone)
	}
	return style.Hex(lightTone)
}

func (a *App) noteTone(label string) func() style.Color {
	return func() style.Color {
		_ = a.appearanceRevision.Get()
		return noteToneFor(a.appearanceDark(), label)
	}
}
func noteProgress(value float32, color style.Color) {
	value = max(float32(0), min(float32(1), value))
	ui.Box().Style(style.Width(style.Fill), style.Height(4)).Draw(func(p *ui.Painter, r ui.Rect) {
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

func (a *App) renderNoteEntries(entries []account.NoteEntry) {
	grid := ui.Box().Key("note-entries-grid").Style(style.Width(style.Fill), style.Gap(noteCardGap))
	size := grid.Size()
	grid.Style(style.Columns(func() style.TrackList {
		return style.Repeat(noteGridColumns(size.Get().Width, len(entries)), style.Fr(1))
	})).Children(func() {
		for _, entry := range entries {
			tone := a.noteTone(entry.Label)
			ui.Column().Key(entry.Label).Label(entry.Label+" · 便笺卡片").Style(style.Width(style.Fill), style.MinWidth(0), style.Height(noteCardHeight), style.Gap(10), style.Padding(15, 16), style.Radius(16), style.Background(func() style.Color { return tone().Alpha(.045) }), style.BorderWidth(1), style.BorderColor(func() style.Color { return tone().Alpha(.10) })).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(44), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(44), style.Height(44), style.NoShrink(true), style.Radius(13), style.Background(func() style.Color { return tone().Alpha(.08) }), style.Align(style.Center), style.Justify(style.Center)).Children(func() { a.renderNoteIcon(entry.Label) })
					ui.Text(entry.Label).Style(style.MinWidth(0), style.Grow(1), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				ui.Text(entry.Value).Style(style.Width(style.Fill), style.Grow(1), style.FontSize(23), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
				if entry.Current != nil && entry.Max != nil && *entry.Max > 0 {
					progress := float32(*entry.Current) / float32(*entry.Max)
					ui.Dynamic(func() {
						_ = a.appearanceRevision.Get()
						noteProgress(progress, tone())
					})
				} else {
					ui.Box().Style(style.Height(4))
				}
				// Reserve the same footer space even when no deadline/recovery is returned.
				ui.Column().Style(style.Width(style.Fill), style.Height(28), style.Gap(2)).Children(func() {
					if entry.Deadline > 0 {
						ui.Text("本期截止 "+time.Unix(entry.Deadline, 0).Local().Format("01-02 15:04")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
					}
					if entry.RecoverySeconds != nil && *entry.RecoverySeconds > 0 {
						ui.Textf("查询时距回满 %s", calendarRemaining(*entry.RecoverySeconds)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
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
