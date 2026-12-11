package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type verificationClient interface {
	CreateVerification(context.Context, *account.VerificationRequired) (*account.Verification, error)
	CompleteVerification(context.Context, *account.Verification, account.VerificationAnswer) (context.Context, error)
}

func (a *App) renderVerificationButton(code string, notes bool) {
	c := ui.Current()
	g := a.accountState().game(code)
	if false { // All games now have built-in verification
		ui.Text("本次访问受官方限制；该游戏的内置验证尚未核实，请在官方页面完成验证。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		ui.Button("打开米游社官方页面").OnClick(func() {
			c.OpenURL(officialCommunityURL(code))
		})
		return
	}
	s := a.accountState()
	revision := g.chronicle.revisionSignal()
	if notes {
		revision = g.notes.revisionSignal()
	}
	busy := func() bool {
		_ = revision.Get()
		_ = s.revisionSignal().Get()
		if notes {
			return g.notes.verificationBusy || g.notes.action.busy
		}
		return g.chronicle.verificationBusy || g.chronicle.action.busy
	}
	ui.Button(func() string {
		if busy() {
			return "等待官方验证…"
		}
		return "完成官方验证"
	}).Style(style.Padding(9, 14), style.Radius(12), style.Background(style.Palette.Accent.Alpha(.12)), style.TextColor(style.Palette.Accent)).Disabled(func() bool { return busy() || s.authBlocked() }).OnClick(func() {
		a.startVerification(code, notes)
	})
	ui.Text("弹出官方验证码，请手动完成；成功后仅重试本次查询一次。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}
func (a *App) startVerification(code string, notes bool) {
	s := a.accountState()
	g := s.game(code)
	client, ok := s.client.(verificationClient)
	if !ok {
		return
	}
	request, identity, key := g.chronicle.verification, g.chronicle.identity, g.chronicle.verificationKey
	if notes {
		request, identity = g.notes.verification, g.notes.identity
	}
	if request == nil || (notes && g.notes.verificationBusy) || (!notes && g.chronicle.verificationBusy) {
		return
	}
	ctx, cancel := context.WithTimeout(a.accountContext(), 10*time.Minute)
	aid := chronicleAccountID(s, code)
	current := func() bool {
		if a.accountState() != s || chronicleAccountID(s, code) != aid || s.authBlocked() {
			return false
		}
		r, ok := g.role()
		if !ok {
			return false
		}
		expected := aid + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
		if notes {
			return g.notes.identity == identity && identity == expected && g.notes.verification == request
		}
		return g.chronicle.identity == identity && identity == expected && g.chronicle.verification == request
	}
	// Chronicle identities use the same account/role tuple as notes.
	setBusy := func(b bool) {
		if notes {
			g.notes.verificationBusy = b
			g.notes.changed()
		} else {
			g.chronicle.verificationBusy = b
			g.chronicle.changed()
		}
	}
	message := func(m string) {
		if notes {
			g.notes.message = m
			g.notes.changed()
		} else {
			g.chronicle.messages[key] = m
			g.chronicle.changed()
		}
	}

	syncIdentity := accountSyncIdentity(s, g, code)
	retry := func(verified context.Context) {
		a.rememberAccountVerification(code, syncIdentity, verified)
		verified = account.WithVerifiedRecordContext(verified, verified)
		if notes {
			a.refreshNotesWithContext(code, verified)
		} else {
			section, previous := chronicleVerificationTarget(key)
			a.refreshChronicleSection(code, section, previous, verified)
		}
	}
	a.runOfficialVerification(ctx, cancel, client, request, current, setBusy, message, retry, func(success bool) { a.accountSyncVerificationFinished(code, syncIdentity, success) })
}

// All read-only pages use the same official, user-completed verification window.
func (a *App) runOfficialVerification(ctx context.Context, cancel context.CancelFunc, client verificationClient, request *account.VerificationRequired, current func() bool, setBusy func(bool), message func(string), retry func(context.Context), finished func(bool)) {
	if a.verificationActive {
		cancel()
		message("已有官方验证窗口，请先完成或关闭它。")
		return
	}
	a.verificationActive = true
	released := false
	release := func(success bool) {
		if released {
			return
		}
		released = true
		a.verificationActive = false
		finished(success)
		a.continueVisitedAccountSync()
	}
	finishError := func(err error) {
		cancel()
		defer release(false)
		if current() {
			setBusy(false)
			message("官方验证未完成：" + accountError(err) + "。缓存保留，可手动重试。")
		}
	}
	setBusy(true)
	message("正在创建官方验证码…")
	go func() {
		challenge, err := client.CreateVerification(ctx, request)
		a.Update(func() {
			if !current() {
				cancel()
				release(false)
				return
			}
			if err != nil {
				finishError(err)
				return
			}
			documentURL, closeDocument, err := newVerificationDocument()
			if err != nil {
				finishError(errors.New("无法创建本机验证页面"))
				return
			}
			w := mygo.NewWindow(mygo.WindowOptions{Title: "米游社 · 官方安全验证", Width: 380, Height: 430, UseContentSize: true, DisableResize: true, DisableMaximize: true, Page: mygo.PageOptions{Session: mygo.NewEphemeralSession()}})
			page := w.Page()
			running, completed := false, false
			go func() {
				<-ctx.Done()
				a.Update(func() {
					if !completed {
						completed = true
						w.Close()
						defer release(false)
						if current() {
							setBusy(false)
							message("官方验证已取消或超时，已有缓存保留。")
						}
					}
				})
			}()
			w.OnClosed(func() {
				closeDocument()
				if !completed {
					cancel()
					defer release(false)
				}
				if current() && !completed {
					setBusy(false)
					message("已取消官方验证，已有缓存保留。")
				}
			})
			page.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
			page.OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
			page.OnDOMReady(func() {
				if running {
					return
				}
				running = true
				var config []byte
				if challenge.GT != "" {
					// geetest v3 (BH3, HYG)
					config, _ = json.Marshal(map[string]any{"gt": challenge.GT, "challenge": challenge.Challenge, "product": "bind", "offline": false, "new_captcha": true})
				} else {
					// geetest v4 (Genshin, HSR, ZZZ)
					config, _ = json.Marshal(map[string]string{"captchaId": challenge.CaptchaID, "riskType": challenge.RiskType, "language": "zho", "product": "bind"})
				}
				script := verificationScript(string(config))
				go func() {
					raw, err := page.EvalContext(ctx, script)
					var answer account.VerificationAnswer
					if err == nil {
						b, e := json.Marshal(raw)
						if e != nil {
							err = e
						} else {
							err = json.Unmarshal(b, &answer)
						}
					}
					a.Update(func() {
						if !current() {
							w.Close()
							cancel()
							release(false)
							return
						}
						if err != nil {
							completed = true
							w.Close()
							finishError(errors.New("验证码未完成或页面加载失败"))
							return
						}
						message("正在向官方确认验证结果…")
						go func() {
							verified, err := client.CompleteVerification(ctx, challenge, answer)
							a.Update(func() {
								if !current() {
									w.Close()
									cancel()
									release(false)
									return
								}
								completed = true
								// The original account context and timeout still bound this retry.
								if err != nil {
									w.Close()
									finishError(err)
									return
								}
								setBusy(false)
								retry(verified)
								release(true)
								// Keep the retry context alive until its bounded timeout, even after the window closes.
								completed = true
								w.Close()
							})
						}()
					})
				}()
			})
			page.LoadURL(documentURL)
			message("请在弹出的窗口中手动完成官方验证码。")
		})
	}()
}

const verificationHTML = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src https://act.mihoyo.com https://*.geetest.com https://*.geevisit.com https://*.gsensebot.com; connect-src https://*.geetest.com https://*.geevisit.com https://*.gsensebot.com; img-src https: data: blob:; style-src 'unsafe-inline' https://*.geetest.com https://*.geevisit.com https://*.gsensebot.com; frame-src https://*.geetest.com https://*.geevisit.com https://*.gsensebot.com"><style>html,body{width:100%;height:100%;overflow:hidden}body{font:13px system-ui;background:#f6f7fb;color:#252938;margin:0}#status{box-sizing:border-box;position:absolute;inset:0;display:flex;align-items:center;justify-content:center;margin:0;padding:24px;text-align:center;color:#656e80;line-height:1.6}.geetest_box .geetest_header .geetest_title,.geetest_box .geetest_subitem{animation:none!important;-webkit-animation:none!important;opacity:1!important;transform:none!important}</style><p id="status">正在加载官方验证组件…</p></html>`

func verificationScript(config string) string {
	// Check if this is v3 (has "gt" field) or v4 (has "captchaId")
	isV3 := strings.Contains(config, "\"gt\":")
	sdkURL := "https://act.mihoyo.com/common/event/libs/geetest-sdk/gt4.js"
	initFunc := "window.initGeetest4"
	if isV3 {
		sdkURL = "https://static.geetest.com/static/tools/gt.js"
		initFunc = "window.initGeetest"
	}
	return `return new Promise((resolve,reject)=>{
 const status=document.getElementById('status');
 const timer=setTimeout(()=>{status.textContent='官方验证码加载超时，请关闭窗口后手动重试。';reject(new Error('load timeout'))},30000);
 const script=document.createElement('script');
 script.src='` + sdkURL + `';
 script.onerror=()=>{clearTimeout(timer);status.textContent='官方验证组件加载失败，请关闭窗口后重试。';reject(new Error('sdk failed'))};
 script.onload=()=>` + initFunc + `(Object.assign({https:true},` + config + `),captcha=>{
  captcha.onReady(()=>{clearTimeout(timer);status.style.display='none';captcha.showCaptcha()});
  captcha.onSuccess(()=>resolve(captcha.getValidate()));
  captcha.onError(()=>{clearTimeout(timer);status.textContent='官方验证码加载失败，请关闭窗口后手动重试。';reject(new Error('captcha failed'))});
  captcha.onClose(()=>reject(new Error('cancelled')));
 });document.head.appendChild(script);
});`
}

// Serve a static document on loopback: the SDK needs an HTTP origin to load its
// stylesheet. No cookies, challenge answers or account API proxy are served.
func newVerificationDocument() (string, func(), error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write([]byte(verificationHTML))
	})}
	go server.Serve(listener)
	return "http://" + listener.Addr().String() + "/", func() { _ = server.Close() }, nil
}
