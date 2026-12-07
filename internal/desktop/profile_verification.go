package desktop

import (
	"context"
	"github.com/busyoGG/hoyo-center/internal/account"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *App) renderProfileVerification(c *ui.Context, code string) {
	if code == "nap" || code == "bh3" || code == "hyg" {
		ui.Text(c, "当前访问受官方限制；该游戏的内置验证尚未核实，请在官方页面完成验证。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
		if ui.Button(c, "打开米游社官方页面").Clicked() {
			c.OpenURL(officialCommunityURL(code))
		}
		return
	}
	v := &a.accountState().game(code).profile
	if ui.Button(c, "完成官方验证").Padding(9, 14).Radius(12).Background(c.Theme().Accent.Alpha(.12)).TextColor(c.Theme().Accent).Disabled(v.action.busy || v.verificationBusy || a.accountState().authBlocked()).Clicked() {
		a.startProfileVerification(code)
	}
	ui.Text(c, "请手动完成官方验证码；成功后仅重试本次查询一次。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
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
	setBusy := func(b bool) { v.verificationBusy = b }
	message := func(m string) { v.messages[key] = m }
	syncIdentity := accountSyncIdentity(s, g, code)
	retry := func(verified context.Context) {
		a.rememberAccountVerification(code, syncIdentity, verified)
		a.refreshProfileWithContext(code, key, account.WithVerifiedRecordContext(verified, verified))
	}
	a.runOfficialVerification(ctx, cancel, client, request, current, setBusy, message, retry, func(success bool) { a.accountSyncVerificationFinished(code, syncIdentity, success) })
}
