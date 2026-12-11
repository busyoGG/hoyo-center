package desktop

import (
	"context"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

// Attempts live only for this application run, independently of cached data.
// A failed/verification-gated request counts as an attempt, not a timer retry.
type accountAutoSync struct {
	periodic         bool
	periodicIdentity string
	periodicPaused   map[string]bool
	visited          bool
	attempted        map[string]bool
	paused           map[string]bool
	challenged       map[string]bool
	inFlight         string
	current          string
	verified         context.Context
	verifiedIdentity string
}

type accountSyncTask struct{ section string }

func accountSyncIdentity(s *accountUIState, g *accountGameUI, code string) string {
	r, ok := g.role()
	if !ok || chronicleAccountID(s, code) == "" {
		return ""
	}
	web, app := "", ""
	if s.web != nil {
		web = s.web.AccountID()
	}
	if s.session != nil {
		app = s.session.AccountID()
	}
	return web + "/" + app + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
}

func (a *App) visitAccountGame(code string) {
	if a.maintenance || a.restartRequired {
		return
	}
	if !accountSupported(code) {
		return
	}
	if a.accountSync == nil {
		a.accountSync = map[string]*accountAutoSync{}
	}
	v := a.accountSync[code]
	if v == nil {
		v = &accountAutoSync{attempted: map[string]bool{}, paused: map[string]bool{}, challenged: map[string]bool{}, periodicPaused: map[string]bool{}}
		a.accountSync[code] = v
	}
	v.visited = true
	a.continueAccountSync(code)
}

func (a *App) nextAccountSync(code string) *accountSyncTask {
	if a.maintenance || a.restartRequired {
		return nil
	}
	v := a.accountSync[code]
	if v == nil || !v.visited {
		return nil
	}
	s := a.accountState()
	if !s.initialized || s.authBlocked() {
		return nil
	}
	g := s.game(code)
	if g.action.busy || g.profile.action.busy || g.profile.verificationBusy || g.notes.action.busy || g.notes.verificationBusy || g.chronicle.action.busy || g.chronicle.verificationBusy || g.resources.action.busy {
		return nil
	}
	identity := accountSyncIdentity(s, g, code)
	if identity == "" {
		return nil
	}
	if v.periodic && v.periodicIdentity != identity {
		v.periodic = false
		v.inFlight = ""
		v.verified = nil
		v.verifiedIdentity = ""
	}
	if v.periodicPaused[identity] {
		v.current = "定时刷新已暂停 · 请手动处理验证或错误后恢复"
		return nil
	}
	if v.paused[identity] {
		v.current = "自动同步已暂停 · 可手动完成验证后继续"
		return nil
	}
	if request, _ := a.accountSyncGate(code); request != nil {
		v.current = "自动同步已暂停 · 请手动完成当前官方验证"
		return nil
	}
	support := account.Game(code)
	sections := []string{}
	if _, ok := s.client.(chronicleClient); ok {
		if support.Overview {
			sections = append(sections, "overview")
		}
		if support.Characters {
			sections = append(sections, "characters")
		}
		if support.Notes {
			sections = append(sections, "notes")
		}
		if support.Calendar {
			sections = append(sections, "calendar")
		}
		for _, mode := range account.BattleModes(support.Biz) {
			sections = append(sections, mode.Key)
		}
	}
	if code == "nap" && s.web != nil {
		if _, ok := s.client.(resourceClient); ok {
			sections = append(sections, "resources")
		}
	}
	if support.Gacha {
		sections = append(sections, "gacha")
	}
	for _, section := range sections {
		key := identity + "/" + section
		if !v.attempted[key] {
			v.attempted[key] = true
			v.inFlight = key
			prefix := "首次自动同步"
			if v.periodic {
				prefix = "定时刷新"
			}
			v.current = prefix + " · 正在读取" + accountSyncSectionName(code, section)
			return &accountSyncTask{section: section}
		}
	}
	v.verified, v.verifiedIdentity = nil, ""
	v.inFlight = ""
	if v.periodic {
		v.periodic = false
		v.periodicIdentity = ""
		v.current = "本轮定时刷新已结束 · 各项结果见对应卡片或页面"
	} else {
		v.current = "首次自动同步已结束 · 各项结果见对应卡片或页面，后续可手动刷新"
	}
	return nil
}

func (a *App) continueAccountSync(code string) {
	// Never start requests while rendering a view or in screenshot tests.
	if !a.running || a.maintenance || a.restartRequired || a.exiting {
		return
	}
	if v := a.accountSync[code]; v != nil {
		id := accountSyncIdentity(a.accountState(), a.accountState().game(code), code)
		if v.periodicPaused[id] {
			return
		}
		if v.periodic {
			if gate, section := a.accountSyncGate(code); gate != nil {
				a.detailRefreshResult(code, section, gate)
				return
			}
		}
	}
	if a.autoVerifyAccountSync(code) {
		return
	}
	task := a.nextAccountSync(code)
	if task == nil {
		return
	}
	ctx := a.accountSyncContext(code)
	switch task.section {
	case "overview", "characters":
		a.refreshProfileWithContext(code, task.section, ctx)
	case "notes":
		a.refreshNotesWithContext(code, ctx)
	case "resources":
		a.refreshResources(code)
	case "gacha":
		a.syncAccountStats(code)
	default:
		a.refreshChronicleSection(code, task.section, false, ctx)
	}
}

func (a *App) continueVisitedAccountSync() {
	for code, v := range a.accountSync {
		if v.visited {
			a.continueAccountSync(code)
		}
	}
}

func accountSyncSectionName(code, section string) string {
	for _, p := range [][2]string{{"overview", "账号概览"}, {"characters", "角色列表"}, {"notes", "便笺"}, {"calendar", "卡池与活动"}, {"resources", "资源余额"}, {"gacha", "抽卡记录"}} {
		if p[0] == section {
			return p[1]
		}
	}
	for _, m := range account.BattleModes(account.Game(code).Biz) {
		if m.Key == section {
			return m.Name
		}
	}
	return "官方数据"
}
func (a *App) renderAccountSyncStatus(code string) {
	ui.Text(func() string {
		if a.pageRevision != nil {
			_ = a.pageRevision.Get()
		}
		if v := a.accountSync[code]; v != nil {
			return v.current
		}
		return ""
	}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}

// Only a gate returned by the in-flight automatic task may open a window.
func (a *App) accountSyncGate(code string) (*account.VerificationRequired, string) {
	g := a.accountState().game(code)
	if g.profile.verification != nil {
		return g.profile.verification, g.profile.verificationKey
	}
	if g.notes.verification != nil {
		return g.notes.verification, "notes"
	}
	if g.chronicle.verification != nil {
		section, _ := chronicleVerificationTarget(g.chronicle.verificationKey)
		return g.chronicle.verification, section
	}
	return nil, ""
}
func (a *App) autoVerifyAccountSync(code string) bool {
	v := a.accountSync[code]
	if v == nil || !v.visited {
		return false
	}
	s := a.accountState()
	g := s.game(code)
	identity := accountSyncIdentity(s, g, code)
	if identity == "" || s.authBlocked() || v.paused[identity] {
		return false
	}
	if g.profile.action.busy || g.notes.action.busy || g.chronicle.action.busy || g.profile.verificationBusy || g.notes.verificationBusy || g.chronicle.verificationBusy {
		return true
	}
	gate, section := a.accountSyncGate(code)
	if gate == nil {
		return false
	}
	key := identity + "/" + section
	if key != v.inFlight {
		return true
	}
	if code != "hk4e" && code != "hkrpg" && code != "nap" && code != "hyg" {
		v.paused[identity] = true
		v.current = "自动同步已暂停 · 该游戏请前往米游社官方页面完成验证"
		return true
	}
	if v.challenged[key] || v.challenged[identity] {
		v.paused[identity] = true
		v.verified, v.verifiedIdentity = nil, ""
		v.current = "本轮已完成或尝试官方验证，查询仍受限制；自动同步已暂停，不再连续弹窗"
		return true
	}
	if a.verificationActive {
		v.current = "等待其他游戏的官方验证完成…"
		return true
	}
	if _, ok := s.client.(verificationClient); !ok {
		v.paused[identity] = true
		return true
	}
	v.challenged[key] = true
	v.challenged[identity] = true
	v.current = "等待手动完成官方验证 · 成功后继续其余同步"
	switch {
	case section == "notes":
		a.startVerification(code, true)
	case g.profile.verification == gate:
		a.startProfileVerification(code)
	default:
		a.startVerification(code, false)
	}
	return true
}
func (a *App) accountSyncVerificationFinished(code, identity string, success bool) {
	if v := a.accountSync[code]; v != nil {
		s := a.accountState()
		if accountSyncIdentity(s, s.game(code), code) != identity {
			return
		}
		if success {
			delete(v.paused, identity)
			v.current = "官方验证已完成 · 正在重试原查询"
		} else {
			v.verified, v.verifiedIdentity = nil, ""
			v.paused[identity] = true
			v.current = "验证取消或未完成，自动同步已暂停 · 可手动重试"
		}
	}
}

// Store only the proof, on the application context rather than popup lifetime.
func (a *App) rememberAccountVerification(code, identity string, verified context.Context) {
	v := a.accountSync[code]
	s := a.accountState()
	if v == nil || identity == "" || s.authBlocked() || accountSyncIdentity(s, s.game(code), code) != identity {
		return
	}
	v.verified = account.WithVerifiedRecordContext(a.accountContext(), verified)
	v.verifiedIdentity = identity
	if v.challenged == nil {
		v.challenged = map[string]bool{}
	}
	v.challenged[identity] = true
}

func (a *App) accountSyncContext(code string) context.Context {
	parent := a.accountContext()
	v := a.accountSync[code]
	if v == nil {
		return parent
	}
	s := a.accountState()
	if s.authBlocked() || accountSyncIdentity(s, s.game(code), code) != v.verifiedIdentity {
		v.verified, v.verifiedIdentity = nil, ""
		return parent
	}
	return account.WithVerifiedRecordContext(parent, v.verified)
}

// Chronicle keys include the history flag; the automatic queue stores sections only.
func chronicleVerificationTarget(key string) (string, bool) {
	section, previous, ok := strings.Cut(key, "/")
	return section, ok && previous == "true"
}
