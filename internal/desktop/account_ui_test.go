package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This is only an injected, temporary test keyring. Tests never construct or call
// the production Vault, secret-tool, a real login request, or a game process.
type accountTestSecrets map[string][]byte

func (m accountTestSecrets) Get(service, key string) ([]byte, error) {
	b, ok := m[service]
	if !ok {
		return nil, account.ErrNotFound
	}
	return b, nil
}
func (m accountTestSecrets) Set(service, key string, b []byte) error {
	m[service] = append([]byte{}, b...)
	return nil
}
func (m accountTestSecrets) Delete(service, key string) error { delete(m, service); return nil }

type accountTestVault struct{ saves int }

func (*accountTestVault) Load() (*account.Credential, *account.Session, error) { return nil, nil, nil }
func (v *accountTestVault) SaveWeb(*account.Credential) error                  { v.saves++; return nil }
func (v *accountTestVault) SaveApp(*account.Session) error                     { v.saves++; return nil }
func (*accountTestVault) ForgetWeb() error                                     { return nil }
func (*accountTestVault) ForgetApp() error                                     { return nil }
func (*accountTestVault) ForgetVerification() error                            { return nil }
func accountFixture(t *testing.T) (*App, *accountUIState) {
	t.Helper()
	a := &App{SelectedCode: "nap"}
	s := &accountUIState{tab: "nap", show: true, games: map[string]*accountGameUI{}, revision: ui.NewSignal(0), vault: &accountTestVault{}, store: account.NewSnapshotStore(t.TempDir())}
	accountUIs[a] = s
	t.Cleanup(func() { delete(accountUIs, a) })
	return a, s
}
func accountFixtureCredentials(t *testing.T) (*account.Credential, *account.Session) {
	t.Helper()
	vault := account.NewVaultWithStore(accountTestSecrets{
		account.WebKeyring: []byte(`{"aid":"123","cookie":"account_id_v2=123; cookie_token_v2=fake-web-secret"}`),
		account.AppKeyring: []byte(`{"aid":"123","mid":"fake-mid","token":"fake-app-secret","device":"12345678-1111-4111-8111-123456789abc"}`),
	})
	web, session, err := vault.Load()
	if err != nil {
		t.Fatal(err)
	}
	return web, session
}
func TestAccountActionGenerationCancellation(t *testing.T) {
	var op accountAction
	firstCtx, first := op.begin(context.Background())
	_, second := op.begin(context.Background())
	if firstCtx.Err() != context.Canceled || op.accepts(first) || !op.accepts(second) {
		t.Fatal("replaced action accepted or old context alive")
	}
	op.stop()
	if op.accepts(second) {
		t.Fatal("cancelled action accepted")
	}
}
func TestAccountStaleOrExpiredConfirmationNeverSaves(t *testing.T) {
	a, s := accountFixture(t)
	web, session := accountFixtureCredentials(t)
	vault := s.vault.(*accountTestVault)
	_, generation := s.appUI.action.begin(context.Background())
	a.cancelAccountQR(true)
	a.acceptAccountQR(true, generation, nil, session)
	if vault.saves != 0 || s.session != nil {
		t.Fatal("cancelled QR saved credentials")
	}
	_, old := s.webUI.action.begin(context.Background())
	_, current := s.webUI.action.begin(context.Background())
	a.acceptAccountQR(false, old, web, nil)
	if !s.webUI.action.accepts(current) || vault.saves != 0 {
		t.Fatal("stale result changed current scan")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, expired := s.webUI.action.begin(ctx)
	a.acceptAccountQR(false, expired, web, nil)
	if vault.saves != 0 || s.webUI.action.busy {
		t.Fatal("expired QR saved credentials")
	}
}
func TestAccountConfirmedAccountMismatchNeverSaves(t *testing.T) {
	a, s := accountFixture(t)
	web, session := accountFixtureCredentials(t)
	s.web = web
	// A syntactically valid but different opaque session comes from a test Vault.
	other := account.NewVaultWithStore(accountTestSecrets{account.AppKeyring: []byte(`{"aid":"456","mid":"fake-mid","token":"fake-app-secret","device":"12345678-1111-4111-8111-123456789abc"}`)})
	_, different, err := other.Load()
	if err != nil {
		t.Fatal(err)
	}
	s.session = session
	_, generation := s.appUI.action.begin(context.Background())
	a.acceptAccountQR(true, generation, nil, different)
	if s.vault.(*accountTestVault).saves != 0 || s.session != session || !strings.Contains(s.appUI.message, "不一致") {
		t.Fatal("mismatched account changed original authorization")
	}
}
func TestAccountClearOnlyRelevantGameState(t *testing.T) {
	a, s := accountFixture(t)
	for _, code := range []string{"nap", "hkrpg", "hk4e"} {
		g := s.game(code)
		g.roles = []account.Role{{GameUID: code}}
		g.snapshot = &account.Snapshot{}
		g.action.begin(context.Background())
	}
	a.clearAccountGames("hkrpg", "hk4e")
	if s.game("nap").snapshot == nil || !s.game("nap").action.busy {
		t.Fatal("App logout cleared unrelated ZZZ state")
	}
	for _, code := range []string{"hkrpg", "hk4e"} {
		g := s.game(code)
		if g.snapshot != nil || len(g.roles) != 0 || g.action.busy {
			t.Fatal("App logout retained in-memory data")
		}
	}
}
func TestAccountSafeChineseErrors(t *testing.T) {
	inputs := []error{account.ErrKeyring, account.ErrConsent, account.ErrAccountMismatch, account.ErrCredentials, account.ErrSnapshot, context.DeadlineExceeded, fmt.Errorf("GET https://private.test/?authkey=fake-secret: %w", account.ErrRoleMismatch), errors.New("cookie_token=fake-secret raw response stack"), &account.APIError{Operation: "secret-url", Code: -100}, &account.APIError{Operation: "secret-url", Code: -464}, &account.APIError{Operation: "secret-url", HTTPStatus: 503}}
	for _, err := range inputs {
		msg := accountError(err)
		if msg == "" || strings.Contains(msg, "secret") || strings.Contains(msg, "https://") || strings.Contains(msg, "stack") {
			t.Fatalf("unsafe message: %q", msg)
		}
	}
}
func TestAccountNativeQRBitmapQuietZone(t *testing.T) {
	img, err := accountQRImage("https://user.mihoyo.com/login-platform/mobile.html?ticket=local-test")
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() != b.Dy() || b.Dx() < 100 {
		t.Fatal("QR bitmap invalid")
	}
	dark := 0
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r == 0 && g == 0 && b == 0 {
				dark++
			}
			if (x < 10 || y < 10) && (r != 65535 || g != 65535 || b != 65535) {
				t.Fatal("missing white QR quiet zone")
			}
		}
	}
	if dark == 0 {
		t.Fatal("blank QR placeholder")
	}
}
func TestAccountRoleIsolationAndPrecision(t *testing.T) {
	roles := []account.Role{{GameBiz: "nap_cn", GameUID: "1"}, {GameBiz: "hk4e_cn", GameUID: "2"}, {GameBiz: "hkrpg_cn", GameUID: "3"}}
	for code, uid := range map[string]string{"nap": "1", "hk4e": "2", "hkrpg": "3"} {
		filtered := filterAccountRoles(roles, code)
		if len(filtered) != 1 || filtered[0].GameUID != uid {
			t.Fatal("role filtering crossed games")
		}
	}
	if accountText(json.Number("90071992547409931234")) != "90071992547409931234" || accountText(nil) != "—" {
		t.Fatal("identifier precision/missing field changed")
	}
}
func TestAccountConsentWidgetAndReturnRouting(t *testing.T) {
	a, s := accountFixture(t)
	tt := ui.NewTester(func() { a.renderAccountPage("nap") }, 1000, 1500)
	if !tt.HasText("调频统计") || !tt.HasText("SToken 是 App 账号级凭据") {
		t.Fatal("account page/permission warning missing")
	}
	if err := tt.Click("授权 App 账号…"); err != nil {
		t.Fatal(err)
	}
	if !s.appUI.consent || s.appUI.action.busy || !tt.HasText("我了解权限，生成 App 二维码") {
		t.Fatal("permission gate did not precede network action")
	}
	if err := tt.Click("暂不授权"); err != nil {
		t.Fatal(err)
	}
	if s.appUI.consent || s.appUI.action.busy {
		t.Fatal("declining consent started authorization")
	}
	if err := tt.Click("‹ 返回游戏详情"); err != nil {
		t.Fatal(err)
	}
	if s.show {
		t.Fatal("return did not close in-card account page")
	}
	a.openAccount("hkrpg")
	if s.tab != "hkrpg" || !s.show {
		t.Fatal("stats routing did not select game")
	}
}
func TestAccountStarWidgetsSeparateProgressAndNeverInventPulls(t *testing.T) {
	a, s := accountFixture(t)
	g := s.game("hkrpg")
	g.snapshot = &account.Snapshot{Kind: account.StarRailStatistics, Role: account.Role{GameUID: "100"}, Updated: 1, Index: account.Object{"total_gacha_count": json.Number("150")}, StarPools: []account.StarPool{{Type: account.StarRailPools()[0], Complete: true, Stat: account.Object{"cards": []any{account.Object{"pool_name": "官方测试卡池", "version": "3.0", "total_count": json.Number("100"), "up_count": json.Number("1")}}}, FiveStar: []account.Object{{"item": account.Object{"name": "测试五星"}, "gacha_count": json.Number("75"), "is_up": true}}, Progress: []account.Object{{"gacha_count": json.Number("25")}}}}}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { a.renderAccountSnapshot(g) })
	}, 1100, 1500)
	text := strings.Join(tt.Texts(), "\n")
	for _, expected := range []string{"官方测试卡池", "测试五星", "75 抽", "当前记录进度 25 抽", "联动光锥"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("missing %q in %s", expected, text)
		}
	}
	if strings.Contains(text, "三星记录") {
		t.Fatal("fabricated exact record date or low-rarity history")
	}
	if len(g.snapshot.StarPools[0].FiveStar) != 1 {
		t.Fatal("progress converted into a pull")
	}
}
func TestAccountStatsFollowCurrentGameWithoutCrossGameTabs(t *testing.T) {
	a, s := accountFixture(t)
	s.web = &account.Credential{}
	for _, code := range []string{"nap", "hkrpg", "hk4e", "hyg"} {
		s.tab = "nap" // stale page must not leak after selecting another game
		tt := ui.NewTester(func() { a.renderAccountPage(code) }, 1100, 1500)
		for _, title := range []struct{ code, text string }{{"nap", "调频统计"}, {"hkrpg", "跃迁统计"}, {"hk4e", "祈愿记录"}} {
			if tt.HasText(title.text) != (code == title.code) {
				t.Fatalf("%s leaked or lost %s", code, title.text)
			}
		}
		if code == "hyg" && s.tab != "hyg" {
			t.Fatal("new game did not switch to its own account features")
		}
	}
}

func TestAccountZZZWidgetsOfficialSOnly(t *testing.T) {
	a, s := accountFixture(t)
	s.web = &account.Credential{} // synthetic signed-in UI; no Vault or network calls
	g := s.game("nap")
	g.roles = []account.Role{{GameUID: "100", GameBiz: "nap_cn"}}
	g.selected = "100"
	g.snapshot = &account.Snapshot{Kind: account.ZZZStatistics, Updated: 1, Index: account.Object{"total_gacha_count": json.Number("100")}, Pools: []account.Object{{"gacha_type": json.Number("2"), "version": "2.0", "next_s_cur_times": json.Number("20"), "cur_records": []any{account.Object{"item_id": "0", "count": "20"}, account.Object{"item_id": "99", "name": "测试 S 级", "count": "80", "record_time": json.Number("1730000000")}}}}}
	tt := ui.NewTester(func() { a.renderAccountPage("nap") }, 1100, 1500)
	text := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(text, "测试 S 级") || !strings.Contains(text, "80 抽") || strings.Contains(text, "信号 #0") || strings.Contains(text, "2024-") {
		t.Fatal("ZZZ official summary/record scope incorrect", text)
	}
}
