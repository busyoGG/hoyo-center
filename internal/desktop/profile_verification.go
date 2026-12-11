package desktop

import (
	"context"
	"github.com/busyoGG/hoyo-center/internal/account"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderProfileVerification(code string) {
	c := ui.Current()
	if false { // All games now have built-in verification
		ui.Text("当前访问受官方限制；该游戏的内置验证尚未核实，请在官方页面完成验证。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Button("打开米游社官方页面").OnClick(func() {
			c.OpenURL(officialCommunityURL(code))
		})
		return
	}
	s := a.accountState()
	v := &s.game(code).profile
	accountRevision := s.revisionSignal()
	profileRevision := v.revisionSignal()
	ui.Button("完成官方验证").Style(style.Padding(9, 14), style.Radius(12), style.Background(style.Palette.Accent.Alpha(.12)), style.TextColor(style.Palette.Accent)).Disabled(func() bool {
		_ = accountRevision.Get()
		_ = profileRevision.Get()
		return v.action.busy || v.verificationBusy || s.authBlocked()
	}).OnClick(func() {
		a.startProfileVerification(code)
	})
	ui.Text("请手动完成官方验证码；成功后仅重试本次查询一次。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}
func (a *App) startProfileVerification(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.profile
	client, ok := s.client.(verificationClient)
	if !ok || v.verification == nil || v.action.busy || v.verificationBusy || s.authBlocked() {
		return
	}
	request, identity, key, aid := v.verification, v.identity, v.verificationKey, chronicleAccountID(s, code)
	ctx, cancel := context.WithTimeout(a.accountContext(), 10*time.Minute)
	current := func() bool {
		if a.accountState() != s || s.authBlocked() || chronicleAccountID(s, code) != aid {
			return false
		}
		r, ok := g.role()
		return ok && v.identity == identity && identity == aid+"/"+r.GameBiz+"/"+r.Region+"/"+r.GameUID && v.verification == request && v.verificationKey == key
	}
	changed := func() {
		if v.revision != nil {
			v.revision.Set(v.revision.Peek() + 1)
		}
	}
	setBusy := func(b bool) { v.verificationBusy = b; changed() }
	message := func(m string) { v.messages[key] = m; changed() }
	syncIdentity := accountSyncIdentity(s, g, code)
	retry := func(verified context.Context) {
		a.rememberAccountVerification(code, syncIdentity, verified)
		a.refreshProfileWithContext(code, key, account.WithVerifiedRecordContext(verified, verified))
	}
	a.runOfficialVerification(ctx, cancel, client, request, current, setBusy, message, retry, func(success bool) { a.accountSyncVerificationFinished(code, syncIdentity, success) })
}
