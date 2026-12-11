package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"image"
	"strconv"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"
)

// All state, including the map, is main-thread-only. Workers capture immutable
// inputs and return through App.Update; they never mutate this map or widgets.
var accountUIs = map[*App]*accountUIState{}

type accountVault interface {
	Load() (*account.Credential, *account.Session, error)
	SaveWeb(*account.Credential) error
	SaveApp(*account.Session) error
	ForgetWeb() error
	ForgetApp() error
	ForgetVerification() error
}
type accountClient interface {
	CreateWebQR(context.Context, string) (*account.QR, error)
	CreateAppQR(context.Context, bool, string) (*account.QR, error)
	PollWebQR(context.Context, *account.QR) (account.WebPoll, error)
	PollAppQR(context.Context, *account.QR) (account.AppPoll, error)
	WebRoles(context.Context, *account.Credential) ([]account.Role, error)
	AppRoles(context.Context, *account.Session) ([]account.Role, error)
	SyncGenshin(context.Context, *account.Session, account.Role, *account.SnapshotStore) (*account.Snapshot, error)
	SyncZZZPulls(context.Context, *account.Session, account.Role, *account.SnapshotStore, func(int)) (*account.Snapshot, error)
	SyncZZZ(context.Context, *account.Credential, account.Role, *account.SnapshotStore) (*account.Snapshot, error)
	SyncStarRail(context.Context, *account.Session, account.Role, *account.SnapshotStore) (*account.Snapshot, error)
}

type accountAction struct {
	ctx          context.Context
	generation   uint64
	cancel       context.CancelFunc
	busy, saving bool
}

func (op *accountAction) stop() {
	if op.cancel != nil {
		op.cancel()
		op.cancel = nil
	}
	op.generation++
	op.busy = false
}
func (op *accountAction) begin(parent context.Context) (context.Context, uint64) {
	op.stop()
	ctx, cancel := context.WithCancel(parent)
	op.cancel = cancel
	op.ctx = ctx
	op.busy = true
	return ctx, op.generation
}
func (op *accountAction) accepts(generation uint64) bool {
	return op.generation == generation && op.busy
}

type accountAuthUI struct {
	action            accountAction
	qr                *ui.Bitmap
	scanning, consent bool
	message           string
	consentSignal     *ui.Signal[bool]
}
type accountGameUI struct {
	cultivation cultivationUI
	income      incomeUI
	profile     profileUI
	notes       noteUI
	chronicle   chronicleUI

	resources            resourceUI
	action               accountAction
	roles                []account.Role
	rolesAvailableSignal *ui.Signal[bool]
	selected             string
	selectedSignal       *ui.Signal[string]
	revision             *ui.Signal[int]
	snapshot             *account.Snapshot
	uigf                 *uigfPending
	uigfSignal           *ui.Signal[*uigfPending]
	pullsView            bool
	pullsSignal          *ui.Signal[bool]
	pullPool             string
	pullPage             int
	pool                 string
	poolSignal           *ui.Signal[string]
	message              string
}

// roleSelection keeps the retained selector and the existing account state in sync.
// UI event handlers call acceptRoleSelection before starting any role-scoped work.
func (g *accountGameUI) revisionSignal() *ui.Signal[int] {
	if g.revision == nil {
		g.revision = ui.NewSignal(0)
	}
	return g.revision
}

func (g *accountGameUI) changed() {
	revision := g.revisionSignal()
	revision.Set(revision.Peek() + 1)
}

func (g *accountGameUI) uigfSelection() *ui.Signal[*uigfPending] {
	if g.uigfSignal == nil {
		g.uigfSignal = ui.NewSignal(g.uigf)
	}
	return g.uigfSignal
}

func (g *accountGameUI) setUIGF(pending *uigfPending) {
	g.uigf = pending
	g.uigfSelection().Set(pending)
	g.changed()
}

func (g *accountGameUI) rolesAvailable() *ui.Signal[bool] {
	if g.rolesAvailableSignal == nil {
		g.rolesAvailableSignal = ui.NewSignal(len(g.roles) > 0)
	}
	return g.rolesAvailableSignal
}

func (g *accountGameUI) setRoles(roles []account.Role) {
	g.roles = roles
	if g.rolesAvailableSignal != nil {
		g.rolesAvailableSignal.Set(len(roles) > 0)
	}
	g.changed()
}

func (g *accountGameUI) pullsSelection() *ui.Signal[bool] {
	if g.pullsSignal == nil {
		g.pullsSignal = ui.NewSignal(g.pullsView)
	}
	return g.pullsSignal
}

func (g *accountGameUI) setPullsView(open bool) {
	g.pullsView = open
	if g.pullsSignal != nil {
		g.pullsSignal.Set(open)
	}
}

func (g *accountGameUI) poolSelection() *ui.Signal[string] {
	if g.poolSignal == nil {
		g.poolSignal = ui.NewSignal(g.pool)
	}
	if g.poolSignal.Peek() != g.pool {
		g.poolSignal.Set(g.pool)
	}
	return g.poolSignal
}
func (g *accountGameUI) setPool(value string) {
	g.pool = value
	if g.poolSignal != nil {
		g.poolSignal.Set(value)
	}
}
func (g *accountGameUI) roleSelection() *ui.Signal[string] {
	if g.selectedSignal == nil {
		g.selectedSignal = ui.NewSignal(g.selected)
	}
	if g.selectedSignal.Peek() != g.selected {
		g.selectedSignal.Set(g.selected)
	}
	return g.selectedSignal
}
func (g *accountGameUI) setSelectedRole(value string) {
	g.selected = value
	if g.selectedSignal != nil {
		g.selectedSignal.Set(value)
	}
}
func (g *accountGameUI) acceptRoleSelection() { g.selected = g.roleSelectionValue() }
func (g *accountGameUI) roleSelectionValue() string {
	if g.selectedSignal == nil {
		return g.selected
	}
	return g.selectedSignal.Peek()
}

type accountUIState struct {
	cultivation bool
	income      bool
	chronicle   bool
	profile     bool

	initialized, loading, show bool
	manageAuth                 bool
	showDataNotes              bool
	tab                        string
	web                        *account.Credential
	session                    *account.Session
	webUI, appUI               accountAuthUI
	games                      map[string]*accountGameUI
	vault                      accountVault
	client                     accountClient
	store                      *account.SnapshotStore
	message                    string
	scroll                     *ui.ScrollState
	revision                   *ui.Signal[int]
}

func newAccountUI() *accountUIState {
	vault := account.NewVault()
	return &accountUIState{tab: "nap", games: map[string]*accountGameUI{}, vault: vault, client: account.NewClientWithVault(vault), store: account.NewSnapshotStore(accountStateDir()), revision: ui.NewSignal(0)}
}
func (s *accountUIState) revisionSignal() *ui.Signal[int] {
	if s.revision == nil {
		s.revision = ui.NewSignal(0)
	}
	return s.revision
}

func (s *accountUIState) changed() {
	if s.revision != nil {
		s.revision.Set(s.revision.Peek() + 1)
	}
}
func accountStateDir() string { return apppaths.State() }
func (a *App) accountState() *accountUIState {
	s := accountUIs[a]
	if s == nil {
		s = newAccountUI()
		accountUIs[a] = s
	}
	return s
}
func (s *accountUIState) game(code string) *accountGameUI {
	g := s.games[code]
	if g == nil {
		g = &accountGameUI{}
		s.games[code] = g
	}
	return g
}
func (a *App) accountContext() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}
func (a *App) initAccount() {
	s := a.accountState()
	if s.initialized {
		return
	}
	s.initialized = true
	a.restoreAccount()
}
func (a *App) restoreAccount() {
	s := a.accountState()
	if s.loading || s.webUI.action.busy || s.appUI.action.busy {
		return
	}
	s.loading = true
	s.message = "正在读取系统密钥环…"
	s.changed()
	vault := s.vault
	go func() {
		web, session, err := vault.Load()
		a.Update(func() {
			defer a.accountState().changed()
			s.loading = false
			if err != nil {
				s.message = accountError(err)
				return
			}
			a.clearAccountGames("nap", "hkrpg", "hk4e", "bh3", "hyg")
			s.web = web
			s.session = session
			s.message = "凭据只保存在系统密钥环；不读取浏览器 Cookie，不启动游戏。"
			if web != nil {
				a.loadAccountRoles("nap")
			}
			if session != nil {
				if web == nil {
					a.loadAccountRoles("nap")
				}
				a.loadAccountRoles("hkrpg")
			}
		})
	}()
}

// openAccount is a routing-only entry point: it never stops updater/launch work.
// Main's page router can call closeAccount when opening the playtime page.
func (a *App) openAccount(code string) {
	a.wikiGame = ""
	if a.reminders != nil {
		a.reminders.show = false
	}
	a.screenshotGame = ""
	s := a.accountState()
	s.show = true
	s.chronicle = false
	s.profile = false
	s.income = false
	s.cultivation = false
	s.tab = ""
	if accountSupported(code) {
		s.tab = code
		if code == "nap" {
			s.game(code).setPullsView(false)
			s.game(code).uigf = nil
		}
	}
	a.routeChanged()
}
func (a *App) closeAccount()            { s := a.accountState(); s.show = false; s.changed(); a.routeChanged() }
func accountSupported(code string) bool { return account.Game(code).Overview }
func (s *accountUIState) accountID() string {
	if s.web != nil {
		return s.web.AccountID()
	}
	if s.session != nil {
		return s.session.AccountID()
	}
	return ""
}
func (s *accountUIState) authBlocked() bool {
	return s.loading || s.webUI.action.saving || s.appUI.action.saving
}
func (s *accountUIState) auth(app bool) *accountAuthUI {
	if app {
		return &s.appUI
	}
	return &s.webUI
}
func (a *App) cancelAccountQR(app bool) {
	s := a.accountState()
	u := s.auth(app)
	if u.action.saving {
		return
	}
	defer s.changed()
	u.action.stop()
	u.scanning = false
	u.qr = nil
	u.consent = false
	u.message = "已取消本次扫码，未更改已保存凭据。"
}
func accountQRImage(raw string) (image.Image, error) {
	qr, err := qrcode.New(raw, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	// Integer-sized modules and a native white quiet zone. No webview or remote QR.
	return qr.Image(-5), nil
}
func (a *App) startAccountQR(app bool) {
	s := a.accountState()
	u := s.auth(app)
	if s.authBlocked() || (app && !u.consent) {
		return
	}
	// A single active QR prevents two different accounts being confirmed together.
	a.cancelAccountQR(!app)
	ctx, generation := u.action.begin(a.accountContext())
	ctx, expire := context.WithTimeout(ctx, 3*time.Minute)
	u.action.ctx = ctx
	u.scanning = true
	u.qr = nil
	u.message = "正在请求官方二维码…"
	s.changed()
	client := s.client
	expected := s.accountID()
	go func() {
		defer expire()
		var qr *account.QR
		var err error
		if app {
			qr, err = client.CreateAppQR(ctx, true, expected)
		} else {
			qr, err = client.CreateWebQR(ctx, expected)
		}
		if err != nil {
			a.accountQRFailure(app, generation, err)
			return
		}
		bitmap, err := accountQRImage(qr.URL())
		if err != nil {
			a.accountQRFailure(app, generation, account.ErrInvalidResponse)
			return
		}
		a.Update(func() {
			defer a.accountState().changed()
			if !u.action.accepts(generation) {
				return
			}
			u.qr = ui.NewBitmap(bitmap).Pixelated()
			u.message = "请用米游社 App 扫码，并在手机确认。二维码最多显示 3 分钟。"
		})
		for {
			select {
			case <-ctx.Done():
				a.accountQRFailure(app, generation, ctx.Err())
				return
			default:
			}
			var status account.QRStatus
			var web *account.Credential
			var session *account.Session
			if app {
				var p account.AppPoll
				p, err = client.PollAppQR(ctx, qr)
				status = p.Status
				session = p.Session
			} else {
				var p account.WebPoll
				p, err = client.PollWebQR(ctx, qr)
				status = p.Status
				web = p.Credential
			}
			if err != nil {
				a.accountQRFailure(app, generation, err)
				return
			}
			switch status {
			case account.Confirmed:
				a.Update(func() {
					defer a.accountState().changed()
					a.acceptAccountQR(app, generation, web, session)
				})
				return
			case account.Expired, account.Cancelled:
				a.accountQRFailure(app, generation, context.DeadlineExceeded)
				return
			case account.Scanned:
				a.Update(func() {
					defer a.accountState().changed()
					if u.action.accepts(generation) {
						u.message = "已扫码，请在手机核对账号与授权权限并确认。"
						a.accountState().changed()
					}
				})
			case account.Waiting:
			default:
				a.accountQRFailure(app, generation, account.ErrInvalidResponse)
				return
			}
			timer := time.NewTimer(2 * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				a.accountQRFailure(app, generation, ctx.Err())
				return
			case <-timer.C:
			}
		}
	}()
}
func (a *App) accountQRFailure(app bool, generation uint64, err error) {
	a.Update(func() {
		defer a.accountState().changed()
		u := a.accountState().auth(app)
		if !u.action.accepts(generation) {
			return
		}
		u.action.stop()
		a.accountState().changed()
		u.scanning = false
		u.qr = nil
		u.consent = false
		u.message = accountError(err)
	})
}

// Cancellation and confirmation are linearized on the UI thread. A stale poll
// cannot even enqueue a Vault save. Once saving starts, all auth mutations are
// disabled until the atomic Vault operation returns (keyring calls cannot cancel).
func (a *App) acceptAccountQR(app bool, generation uint64, web *account.Credential, session *account.Session) {
	s := a.accountState()
	u := s.auth(app)
	if !u.action.accepts(generation) {
		return
	}
	if u.action.ctx != nil && u.action.ctx.Err() != nil {
		u.action.stop()
		u.qr = nil
		u.scanning = false
		u.consent = false
		u.message = accountError(context.DeadlineExceeded)
		return
	}
	aid := ""
	if app {
		if session != nil {
			aid = session.AccountID()
		}
	} else if web != nil {
		aid = web.AccountID()
	}
	if aid == "" || (s.accountID() != "" && s.accountID() != aid) {
		u.action.stop()
		u.qr = nil
		u.scanning = false
		u.consent = false
		u.message = accountError(account.ErrAccountMismatch)
		return
	}
	u.qr = nil
	u.scanning = false
	u.action.saving = true
	u.message = "手机确认成功，正在保存到系统密钥环…"
	vault := s.vault
	go func() {
		var err error
		if app {
			err = vault.SaveApp(session)
		} else {
			err = vault.SaveWeb(web)
		}
		a.Update(func() {
			defer a.accountState().changed()
			u.action.saving = false
			u.action.stop()
			u.consent = false
			a.accountState().changed()
			if err != nil {
				u.message = accountError(err) + " 原登录状态未更改。"
				return
			}
			if app {
				s.session = session
				if s.web == nil {
					a.loadAccountRoles("nap")
				}
				a.clearAccountGames("hkrpg", "hk4e", "bh3", "hyg")
				a.loadAccountRoles("hkrpg")
			} else {
				s.web = web
				a.clearAccountGames("nap")
				a.loadAccountRoles("nap")
			}
			u.message = "已保存到系统密钥环。扫码成功不代表统计接口权限已验证。"
		})
	}()
}
func (a *App) clearAccountGames(codes ...string) {
	s := a.accountState()
	if client, ok := s.client.(interface{ ClearRecordSessions() }); ok {
		client.ClearRecordSessions()
	}
	for _, code := range codes {
		if v := a.accountSync[code]; v != nil {
			v.verified, v.verifiedIdentity = nil, ""
		}
		g := s.game(code)
		a.resetResources(code)
		a.resetNotes(code)
		a.resetProfile(code)
		a.resetIncome(code)
		a.resetCultivation(code)
		a.resetChronicle(code)
		g.action.stop()
		g.setRoles(nil)
		g.setSelectedRole("")
		g.snapshot = nil
		g.setUIGF(nil)
		g.setPullsView(false)
		g.message = ""
		g.pool = ""
	}
}
func (a *App) forgetAccount(app bool) {
	s := a.accountState()
	if s.authBlocked() {
		return
	}
	a.cancelAccountQR(false)
	a.cancelAccountQR(true)
	u := s.auth(app)
	u.action.busy = true
	u.action.saving = true
	u.message = "正在删除本机密钥环凭据…"
	s.changed()
	vault := s.vault
	go func() {
		var err error
		if app {
			err = vault.ForgetApp()
		} else {
			err = vault.ForgetWeb()
		}
		if err == nil {
			_ = vault.ForgetVerification()
		}
		a.Update(func() {
			defer a.accountState().changed()
			u.action.saving = false
			u.action.stop()
			a.accountState().changed()
			if err != nil {
				u.message = accountError(err) + " 尚未退出，原凭据仍保留。"
				return
			}
			if app {
				s.session = nil
				s.game("nap").action.stop()
				if s.web == nil {
					a.clearAccountGames("nap")
				}
				a.clearAccountGames("hkrpg", "hk4e", "bh3", "hyg")
			} else {
				s.web = nil
				a.clearAccountGames("nap")
				if s.session != nil {
					a.loadAccountRoles("nap")
				}
			}
			u.message = "已删除本机凭据；本地统计历史保留。这不代表服务端吊销令牌，其他设备请在官方账号安全中心管理。"
		})
	}()
}
func (a *App) loadAccountRoles(code string) {
	s := a.accountState()
	if s.loading || s.authBlocked() {
		return
	}
	g := s.game(code)
	if g.action.busy {
		return
	}
	web, session, client := s.web, s.session, s.client
	if code == "nap" && web == nil && session == nil || code != "nap" && session == nil {
		return
	}
	// AppRoles is one request for the App-authorized games; apply to independent
	// selectors but never overwrite a game currently syncing another selected role.
	ctx, generation := g.action.begin(a.accountContext())
	g.message = "正在获取国服角色…"
	g.changed()
	go func() {
		var roles []account.Role
		var err error
		if code == "nap" && web != nil {
			roles, err = client.WebRoles(ctx, web)
		} else {
			roles, err = client.AppRoles(ctx, session)
		}
		a.Update(func() {
			if !g.action.accepts(generation) {
				return
			}
			defer g.changed()
			g.action.stop()
			if err != nil {
				g.message = accountError(err)
				return
			}
			codes := []string{code}
			if code != "nap" {
				codes = []string{"hk4e", "hkrpg", "bh3", "hyg"}
			}
			for _, target := range codes {
				dst := s.game(target)
				if target != code && dst.action.busy {
					continue
				}
				dst.setRoles(filterAccountRoles(roles, target))
				dst.setSelectedRole("")
				dst.snapshot = nil
				if len(dst.roles) > 0 {
					dst.setSelectedRole(accountRoleLabel(dst.roles[0]))
					a.loadAccountSnapshot(target)
				} else {
					dst.message = "已授权，但未返回该游戏的国服角色。扫码成功不代表统计可用。"
				}
			}
			a.continueVisitedAccountSync()
		})
	}()
}
func filterAccountRoles(roles []account.Role, code string) []account.Role {
	biz := account.Game(code).Biz
	out := []account.Role{}
	for _, r := range roles {
		if r.GameBiz == biz {
			out = append(out, r)
		}
	}
	return out
}
func accountRoleLabel(r account.Role) string {
	return fmt.Sprintf("%s · %s · UID %s", r.Nickname, r.RegionName, r.GameUID)
}
func (g *accountGameUI) role() (account.Role, bool) {
	for _, r := range g.roles {
		if accountRoleLabel(r) == g.selected {
			return r, true
		}
	}
	return account.Role{}, false
}
func accountSnapshotGame(code string) string {
	if code == "nap" {
		return "zzz"
	}
	if code == "hk4e" {
		return "genshin"
	}
	return "star-rail"
}
func (a *App) loadAccountSnapshot(code string) {
	if !account.Game(code).Gacha {
		return
	}
	s := a.accountState()
	g := s.game(code)
	g.snapshot = nil
	g.setUIGF(nil)
	g.pullPool = ""
	g.pullPage = 0
	g.message = "已切换角色 · 点击同步更新记录"
	g.changed()
	r, ok := g.role()
	aid := s.accountID()
	if !ok || aid == "" {
		return
	}
	store := s.store
	ctx, generation := g.action.begin(a.accountContext())
	go func() {
		snap, err := store.Load(aid, accountSnapshotGame(code), r)
		a.Update(func() {
			defer g.changed()
			if !g.action.accepts(generation) || ctx.Err() != nil {
				return
			}
			g.action.stop()
			defer a.continueAccountSync(code)
			if err == nil {
				g.snapshot = snap
				g.message = "已读取本机统计快照；点击同步更新官方数据。"
			} else if !errors.Is(err, account.ErrNotFound) {
				g.message = accountError(err)
			}
		})
	}()
}
func (a *App) syncAccountStats(code string) {
	if !account.Game(code).Gacha {
		return
	}
	s := a.accountState()
	g := s.game(code)
	if g.action.busy || s.authBlocked() {
		return
	}
	r, ok := g.role()
	if !ok {
		return
	}
	web, session, client, store := s.web, s.session, s.client, s.store
	if code == "nap" && web == nil && session == nil || code != "nap" && session == nil {
		return
	}
	ctx, generation := g.action.begin(a.accountContext())
	g.message = "正在同步官方卡池汇总与高稀有记录，不启动游戏…"
	if code == "hk4e" {
		g.message = "正在同步祈愿记录…"
	}
	g.changed()
	go func() {
		var snap *account.Snapshot
		var err error
		message := "同步完成 · 已保存到本机"
		switch code {
		case "nap":
			snap, message = syncZZZRecords(ctx, client, web, session, r, store, func(n int) {
				a.Update(func() {
					if g.action.accepts(generation) {
						g.message = fmt.Sprintf("官方统计已处理 · 正在同步逐抽记录，已读取 %d 抽", n)
						g.changed()
					}
				})
			})
		case "hkrpg":
			snap, err = client.SyncStarRail(ctx, session, r, store)
		case "hk4e":
			snap, err = client.SyncGenshin(ctx, session, r, store)
		}
		a.Update(func() {
			if !g.action.accepts(generation) {
				return
			}
			defer g.changed()
			g.action.stop()
			defer a.continueAccountSync(code)
			if err != nil {
				a.detailRefreshResult(code, "gacha", err)
				g.message = accountError(err) + " 原有快照未替换。"
				return
			}
			if snap != nil {
				g.snapshot = snap
			}
			g.pullPage = 0
			g.message = message
		})
	}()
}

// No raw error strings, URLs, response bodies, or keyring command stderr reach UI.
func accountError(err error) string {
	switch {
	case errors.Is(err, account.ErrKeyring):
		return "系统密钥环不可用，请解锁后重试；凭据不会保存到文件。"
	case errors.Is(err, account.ErrAccountMismatch):
		return "扫码账号与当前账号不一致，未保存凭据；请先删除对应旧授权，或使用同一账号扫码。"
	case errors.Is(err, account.ErrRoleMismatch):
		return "官方返回的账号／角色与所选角色不一致，已停止读取。"
	case errors.Is(err, account.ErrConsent):
		return "请先明确同意 App 账号级 SToken 权限，再生成二维码。"
	case errors.Is(err, account.ErrCredentials):
		return "授权凭据无法读取或已失效，请重新扫码；不会显示或导出凭据。"
	case errors.Is(err, account.ErrSnapshot):
		return "本机统计快照无法读取或保存；旧历史未被静默覆盖，请检查状态目录权限。"
	case errors.Is(err, context.DeadlineExceeded):
		return "二维码或请求已超时／过期，请重新生成或重试。"
	case errors.Is(err, context.Canceled):
		return "操作已取消，未更改当前登录状态。"
	case errors.Is(err, account.ErrInvalidResponse):
		return "官方返回数据不完整，已停止处理；请稍后重试。"
	}
	var api *account.APIError
	if errors.As(err, &api) {
		if api.HTTPStatus != 0 {
			return fmt.Sprintf("官方服务暂不可用（HTTP %d），请稍后重试。", api.HTTPStatus)
		}
		if api.Code == -100 || api.Code == -101 || api.Code == -10001 {
			return "官方未接受本次授权，请检查手机提示或重新授权；扫码成功不等于统计权限可用。"
		}
		return fmt.Sprintf("官方服务暂未完成请求（错误码 %d）；如有安全验证，请在官方 App 完成。", api.Code)
	}
	return "无法完成官方请求，请检查网络并在官方 App 完成必要的安全验证后重试。"
}

func (a *App) renderAccountSidebar() {
	s := a.accountState()
	if s.revision == nil {
		s.revision = ui.NewSignal(0)
	}
	ui.Button("").Label("米游社账号").Key("account-sidebar").Style(style.Width(style.Fill), style.Gap(8)).OnClick(func() {
		a.openAccount(a.SelectedCode)
		s.manageAuth = true
		s.changed()
	}).Children(func() {
		featureIcon("登录米游社账号", 17, style.Palette.Text)
		ui.Text(func() string {
			_ = s.revision.Get()
			if s.loading {
				return "米游社账号 · 读取中…"
			}
			if s.accountID() != "" {
				return "米游社账号 · 已登录"
			}
			return "登录米游社账号"
		})
	})
}
func (a *App) renderStatsEntry(code string) {
	if !account.Game(code).Gacha {
		return
	}
	label := map[string]string{"nap": "调频统计", "hkrpg": "跃迁统计", "hk4e": "祈愿记录"}[code]
	featureButton(label+" ›").Key("account-stats-entry").Style(style.Height(44), style.Grow(1), style.MinWidth(180), style.Padding(10, 16), style.Radius(14)).OnClick(func() {
		a.openAccount(code)
		a.accountState().manageAuth = false
		a.accountState().changed()
	})
}
func (a *App) renderAccountPage(code string) bool {
	s := a.accountState()
	if s.revision == nil {
		s.revision = ui.NewSignal(0)
	}
	if !s.show {
		return false
	}
	s.tab = ""
	if accountSupported(code) {
		s.tab = code
	}
	ui.Column().Key("account-page").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Show(func() bool { return s.tab != "nap" || !s.game("nap").pullsSelection().Get() }, func() {
				featureButton("‹ 返回游戏详情").Style(style.Padding(8, 12), style.Radius(14)).OnClick(func() {
					s.show = false
					s.changed()
					a.routeChanged()
				})
			})
			ui.Show(func() bool { return s.tab == "nap" && s.game("nap").pullsSelection().Get() }, func() {
				featureButton("‹ 返回官方统计").Style(style.Padding(8, 12), style.Radius(14)).OnClick(func() {
					g := s.game("nap")
					g.setPullsView(false)
					g.setUIGF(nil)
				})
			})
			ui.Spacer()
			ui.Row().Style(style.Gap(10), style.Wrap(true)).Children(func() {
				ui.Show(func() bool { _ = s.revision.Get(); return s.accountID() != "" }, func() {
					ui.Text(func() string { _ = s.revision.Get(); return "米哈游账号 · " + s.accountID() }).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				featureButton("刷新登录状态").Style(style.FontSize(12)).Disabled(func() bool {
					_ = s.revisionSignal().Get()
					return s.loading || s.webUI.action.busy || s.appUI.action.busy
				}).OnClick(func() {
					a.restoreAccount()
				})
				ui.Show(func() bool { _ = s.revision.Get(); return s.accountID() != "" }, func() {
					featureButton("账号设置").Style(style.FontSize(12)).OnClick(func() { s.manageAuth = true; s.changed() })
				})
			})
		})
		desktopScroll(&s.scroll).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
				ui.Show(func() bool { _ = s.revision.Get(); return s.message != "" }, func() {
					ui.Text(func() string { _ = s.revision.Get(); return s.message }).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})

				ui.Show(func() bool {
					_ = s.revision.Get()
					return s.tab == "" || s.manageAuth || s.accountID() == "" || s.webUI.scanning || s.appUI.scanning || s.appUI.consent
				}, func() {
					a.renderAccountAuth(false)
					a.renderAccountAuth(true)
				})
				if s.tab != "" {
					if s.cultivation {
						a.renderCultivation(s.tab)
					} else if s.income {
						a.renderIncome(s.tab)
					} else if s.profile {
						a.renderCharacters(s.tab)
					} else if s.chronicle {
						a.renderChronicle(s.tab)
					} else {
						if account.Game(s.tab).Gacha {
							a.renderAccountGame(s.tab)
						} else {
							a.renderGameCapabilities(s.tab)
						}
					}
				}
			})
			ui.Row().Style(style.Margin(8, 0, 0, 0)).Children(func() {
				featureButton("数据说明").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).OnClick(func() {
					s.showDataNotes = !s.showDataNotes
					s.changed()
				})
			})
			ui.Show(func() bool { _ = s.revision.Get(); return s.showDataNotes }, func() {
				if s.cultivation {
					ui.Text("计划保存在本机；只计算官方材料需求，不修改游戏等级、不消耗材料。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				} else if s.income {
					ui.Text("官方历史收入统计，不是当前余额；月份以北京时间计，数据可能延迟。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				} else if s.profile {
					ui.Text("账号概览和角色装备来自米游社官方战绩，只读查询。数据是标有时间的快照，不代表游戏内实时状态；未返回字段显示暂不支持，验证受限时保留旧数据。命座/星魂/影画角标仅展示官方明确值，未知不显示为0。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				} else {
					ui.Text("不启动游戏、不读取浏览器 Cookie；凭据仅存系统密钥环。绝区零／星铁默认展示官方汇总与高稀有记录；绝区零的逐抽与 UIGF 在二级入口单独管理。原神保存接口可见逐抽，首次同步可能缺更早历史；首个五星间隔只表示已知抽数。原神 UP 按国服历史卡池时间与名单匹配（社区数据），未知不标；集录不判断定轨命中。分页结束不代表历史完整，当前抽数不等于官方保底。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				}
			})
		})
	})
	return true
}
func (a *App) renderAccountAuth(app bool) {
	s := a.accountState()
	u := s.auth(app)
	title := "米游社网页登录 · 绝区零官方调频"
	if app {
		title = "App 授权 · 五款游戏账号数据"
	}
	if u.consentSignal == nil {
		u.consentSignal = ui.NewSignal(u.consent)
	}
	consentSignal := u.consentSignal
	ui.Column().Key(fmt.Sprintf("account-auth-%t", app)).Style(style.Gap(8), style.Padding(14), style.Radius(18), style.Background(style.Palette.Surface)).Children(func() {
		ui.Text(title).Style(style.FontSize(17))
		if app {
			ui.Text("SToken 是 App 账号级凭据，并非抽卡专用只读权限。仅在明确同意后生成二维码，仍需手机确认；不申请 Game Token。")
		}
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
			ui.Dynamic(func() {
				_ = s.revision.Get()
				signed := s.web != nil
				if app {
					signed = s.session != nil
				}
				label := "扫码登录"
				if signed {
					label = "重新扫码"
				}
				if app {
					label = "授权 App 账号…"
				}
				featureButton(label).Disabled(func() bool { _ = s.revision.Get(); return s.authBlocked() || u.scanning }).OnClick(func() {
					if app {
						u.consent = true
						consentSignal.Set(true)
						s.changed()
					} else {
						a.startAccountQR(false)
					}
				})
				featureButton("删除本机此项凭据").Disabled(func() bool { _ = s.revision.Get(); return s.authBlocked() }).OnClick(func() {
					a.forgetAccount(app)
				})
				if u.scanning {
					featureButton("取消本次扫码").Disabled(func() bool { _ = s.revision.Get(); return u.action.saving }).OnClick(func() { a.cancelAccountQR(app) })
				}
			})
		})
		ui.Show(func() bool {
			_ = s.revision.Get()
			return app && consentSignal.Get() && !u.scanning && !u.action.saving
		}, func() {
			ui.Column().Style(style.Gap(8)).Children(func() {
				ui.Text("是否授予账号级 SToken，用于星铁官方跃迁统计与原神祈愿、绝区零逐抽？这不是只读授权。删除本机凭据不等于官方服务端吊销。")
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
					featureButton("我了解权限，生成 App 二维码").Disabled(func() bool { _ = s.revision.Get(); return s.authBlocked() }).OnClick(func() {
						a.startAccountQR(true)
					})
					featureButton("暂不授权").OnClick(func() { u.consent = false; consentSignal.Set(false); s.changed() })
				})
			})
		})
		ui.Show(func() bool { _ = s.revision.Get(); return u.qr != nil }, func() {
			w, h := u.qr.Size()
			ui.Image(u.qr).Style(style.Width(float32(w)), style.Height(float32(h)))
			ui.Text("仅用米游社 App 扫码；请核对手机上的账号和权限提示。")
		})
		ui.Show(func() bool { _ = s.revision.Get(); return u.message != "" }, func() {
			ui.Text(func() string { _ = s.revision.Get(); return u.message }).Style(style.FontSize(13))
		})
	})
}
func (a *App) renderAccountGame(code string) {
	s := a.accountState()
	g := s.game(code)
	ui.Show(func() bool {
		_ = s.revision.Get()
		if code == "nap" {
			return s.web != nil || s.session != nil
		}
		return s.session != nil
	}, func() {
		if code == "nap" {
			ui.Show(func() bool { return g.pullsSelection().Get() }, func() {
				ui.Dynamic(func() {
					_ = g.revisionSignal().Get()
					a.renderZZZPulls(g)
				})
			}, func() {
				a.renderAccountGameStatistics(code, g, s)
			})
			return
		}
		a.renderAccountGameStatistics(code, g, s)
	}, func() {
		title := map[string]string{"nap": "调频统计", "hkrpg": "跃迁统计", "hk4e": "祈愿记录"}[code]
		ui.Text(title).Style(style.FontSize(26), style.FontWeight(style.Bold))
		if code == "nap" {
			ui.Text("请先使用上方米游社网页登录，读取绝区零角色与官方调频汇总。")
		} else {
			ui.Text("此入口需要上方可选的 App 授权。已有系统密钥环授权可直接使用，无需再次扫码。")
		}
	})
}

func (a *App) renderAccountGameStatistics(code string, g *accountGameUI, s *accountUIState) {
	if g.revision == nil {
		g.revision = ui.NewSignal(0)
	}
	c := ui.Current()
	accent := gachaAccent()

	ink := style.Hex("#FFFFFF")
	if c.Theme().Dark {
		ink = style.Hex("#102E2A")
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(16), style.Padding(22), style.Radius(24), style.Background(accent.Alpha(.07)), style.BorderWidth(1), style.BorderColor(accent.Alpha(.15))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Gap(6)).Children(func() {
				ui.Text("官方统计").Style(style.FontSize(11), style.TextColor(accent))
				title := map[string]string{"nap": "调频统计", "hkrpg": "跃迁统计", "hk4e": "祈愿记录"}[code]
				ui.Text(title).Style(style.FontSize(26), style.FontWeight(style.Bold))
				ui.Text(func() string {
					_ = g.revision.Get()
					if g.snapshot != nil && g.snapshot.Updated != 0 {
						return "更新于 " + time.Unix(g.snapshot.Updated, 0).Local().Format("2006.01.02 15:04")
					}
					return "同步后，记录将保存到本机"
				}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			gachaBadge("本地档案", accent)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
			label := "同步官方统计"
			if code == "nap" {
				label = "同步抽卡记录"
			}
			if code == "hk4e" {
				label = "同步祈愿记录"
			}
			featureButton(label).Style(style.Padding(10, 16), style.Radius(14), style.Background(accent), style.TextColor(ink)).Disabled(func() bool {
				_ = g.revision.Get()
				_ = s.revisionSignal().Get()
				return g.action.busy || s.authBlocked() || len(g.roles) == 0
			}).OnClick(func() {
				a.syncAccountStats(code)
			})

			ui.Show(func() bool { return g.rolesAvailable().Get() }, func() {
				ui.Select(g.roleSelection(), func() []string {
					labels := make([]string, 0, len(g.roles))
					for _, role := range g.roles {
						labels = append(labels, accountRoleLabel(role))
					}
					return labels
				}).Key("account-role-" + code).Disabled(func() bool { _ = g.revision.Get(); return g.action.busy }).OnChange(func() {
					g.acceptRoleSelection()
					a.loadAccountSnapshot(code)
				})
			}, func() {
				ui.Text("暂无可选角色")
			})
			featureButton("刷新角色").Disabled(func() bool {
				_ = g.revision.Get()
				_ = s.revisionSignal().Get()
				return g.action.busy || s.authBlocked()
			}).OnClick(func() {
				a.loadAccountRoles(code)
			})
			if code == "nap" {
				featureButton("逐抽记录 ›").OnClick(func() { g.setPullsView(true); g.setUIGF(nil) })
			}
		})
	})
	ui.Show(func() bool { _ = g.revision.Get(); return g.action.busy }, func() {
		ui.Text("正在后台处理… 可切换游戏，更新／下载任务不受影响。")
	})
	ui.Show(func() bool { _ = g.revision.Get(); return g.message != "" }, func() {
		ui.Text(func() string { _ = g.revision.Get(); return g.message }).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
	if code == "nap" {
		if s.web == nil {
			ui.Text("官方统计需要网页登录；逐抽可使用已有 App 授权。")
		}
	} else {
		a.renderUIGF(code, g)
	}
	ui.Dynamic(func() {
		_ = g.revision.Get()
		if code == "nap" && g.snapshot != nil && g.snapshot.Updated == 0 && len(g.snapshot.Pools) == 0 {
			ui.Text("尚未同步官方统计；逐抽记录单独保存，不计入官方汇总。").Style(style.TextColor(style.Palette.TextMuted))
			return
		}
		if g.snapshot != nil {
			a.renderAccountSnapshot(g)
			if code == "hkrpg" {
				a.renderImportedPulls(g, code)
			}
		}
	})
}

func accountText(v any) string {
	switch x := v.(type) {
	case string:
		if x != "" {
			return x
		}
	case json.Number:
		return x.String()
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return "—"
}
func accountObject(v any) account.Object {
	switch x := v.(type) {
	case account.Object:
		return x
	case map[string]any:
		return account.Object(x)
	}
	return nil
}
func accountObjects(v any) []account.Object {
	out := []account.Object{}
	switch x := v.(type) {
	case []any:
		for _, v := range x {
			if o := accountObject(v); o != nil {
				out = append(out, o)
			}
		}
	case []account.Object:
		out = x
	}
	return out
}
func accountValue(o account.Object, keys ...string) string {
	for _, k := range keys {
		if value := accountText(o[k]); value != "—" {
			return value
		}
	}
	return "—"
}
func accountMetrics(o account.Object, fields ...string) {
	ui.Row().Style(style.Gap(20), style.Wrap(true)).Children(func() {
		for i := 0; i+1 < len(fields); i += 2 {
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.Text(fields[i]).Style(style.FontSize(12))
				ui.Text(accountText(o[fields[i+1]])).Style(style.FontSize(20))
			})
		}
	})
}

var accountZZZPools = []struct {
	kind int
	name string
}{{2, "独家频道"}, {3, "音擎频道"}, {1, "常驻频道"}, {5, "邦布频道"}, {102, "角色复刻"}, {103, "音擎复刻"}}
var accountStarNames = []string{"限定角色", "限定光锥", "联动角色", "联动光锥", "新手跃迁", "常驻跃迁"}

func (a *App) renderAccountSnapshot(g *accountGameUI) {
	snap := g.snapshot
	if snap.Kind == account.GenshinRecords {
		a.renderAccountGenshin(g, snap)
	} else if snap.Kind == account.StarRailStatistics {
		a.renderAccountStar(g, snap)
	} else {
		a.renderAccountZZZ(g, snap)
	}
}
func accountPoolState(v any) string {
	switch accountText(v) {
	case "GACHA_STATE_IN_PROGRESS", "1":
		return "进行中"
	case "GACHA_STATE_ENDED", "2":
		return "已结束"
	case "GACHA_STATE_NOT_START", "3":
		return "未开始"
	}
	return "官方记录"
}
func (a *App) renderAccountStar(g *accountGameUI, snap *account.Snapshot) {
	c := ui.Current()
	kinds := account.StarRailPools()
	if g.pool == "" {
		g.pool = kinds[0]
	}
	// index/brief field names can evolve; display only explicit official fields,
	// never derive totals by expanding five-star intervals into fictional pulls.
	renderStarSummary(snap)
	gachaPanel(func() {
		gachaPanelTitle("卡池统计", "选择卡池，查看高稀有度记录", "五星历史")
		gachaPoolTabs(g, kinds, accountStarNames)
		ui.Dynamic(func() {
			_ = g.poolSelection().Get()
			var selected *account.StarPool
			for i := range snap.StarPools {
				if snap.StarPools[i].Type == g.pool {
					selected = &snap.StarPools[i]
					break
				}
			}
			if selected == nil {
				gachaEmpty("暂无该池的官方快照。历史可能不完整。")
				return
			}
			pool := selected
			if !pool.Complete {
				ui.Text("同步未完成").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			cards := accountObjects(pool.Stat["cards"])
			if len(cards) == 0 {
				gachaEmpty("暂无卡池汇总")
			}
			if len(cards) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10)).Children(func() {
					gachaChannelMetric("跃迁次数", gachaCardTotal(cards, "total_count"), gachaAccent())
					gachaChannelMetric("UP 数量", gachaCardTotal(cards, "up_count"), zzzRarityTone("3", c.Theme().Dark))
					gachaChannelMetric("已保存五星", fmt.Sprint(len(pool.FiveStar)), gachaGold())
				})
				ui.Text("次数与 UP 数量为已返回卡池汇总；五星条数为本机保存记录。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			}
			progress := []string{}
			for _, row := range pool.Progress {
				if n, ok := gachaCount(row, "gacha_count"); ok {
					progress = append(progress, fmt.Sprint(n))
				}
			}
			pity := 90
			if g.pool == "GachaType_EquipmentUp" || g.pool == "GachaType_CollabEquipmentUp" {
				pity = 80
			}
			if g.pool == "GachaType_Newbie" {
				pity = 0
			}
			renderGachaLuck(gachaLuckFromRecords(pool.FiveStar, "gacha_count", pity, false), "五星")
			gachaCurrentProgress(progress, "官方当前记录进度")
			gachaCountLegend("出五星抽数")
			ui.Textf("官方五星记录 · 本机保存 %d 条", len(pool.FiveStar)).Style(style.FontSize(17), style.FontWeight(style.Bold))
			ui.Text("缺少真实时间时按记录 ID 推算约略小时与版本，仅供参考，可能存在小时级误差；临近版本切换保留未确认，真实时间优先。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			if len(pool.FiveStar) == 0 && len(cards) == 0 {
				gachaEmpty("暂无五星记录")
			}
			scale := 90
			if g.pool == "GachaType_EquipmentUp" || g.pool == "GachaType_CollabEquipmentUp" {
				scale = 80
			}
			for _, group := range starVersionGroups(account.StarRailRecordsWithTimes(snap, pool), cards, snap.Role.Region) {
				ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
					gachaVersionHeading("hkrpg", group.version)
					for _, row := range group.rows {
						if group.version != "" && accountText(row["time"]) == "—" && accountText(row["estimated_version"]) != "—" {
							ui.Row().Children(func() { gachaBadge("含推定版本记录 · ID 推算", style.Palette.Accent) })
							break
						}
					}
					for _, card := range group.cards {
						ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
							ui.Text(accountValue(card, "pool_name", "name")).Style(style.FontSize(14), style.FontWeight(style.Bold))
							gachaBadge("跃迁 "+accountText(card["total_count"])+" 抽", gachaAccent())
							gachaBadge("UP "+accountText(card["up_count"]), gachaGold())
							if item := accountObject(card["up_item"]); item != nil {
								gachaBadge("UP："+accountValue(item, "name"), gachaGold())
							}
						})
					}
					if group.version == "" {
						ui.Text("这些记录缺少可确认的版本：ID 规则不适用、临近版本切换或版本日历未覆盖。推算不作为官方时间，不按角色或汇总强行归组。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					}
					if len(group.rows) == 0 {
						ui.Text("该版本仅有卡池汇总，暂无能确认归属的五星明细。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					}
					for _, row := range group.rows {
						if item := accountObject(row["item"]); len(item) > 0 {
							a.gachaRecord(row, item, "gacha_count", scale, "hkrpg")
						}
					}
				})
			}
			// No timestamps are inferred from record IDs, version numbers or intervals.
		})
	})
}
