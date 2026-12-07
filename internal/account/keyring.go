package account

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// SecretStore is a system-keyring boundary; production uses MyGo. Implementations
// must not fall back to files or include secret bytes in errors.
type SecretStore interface {
	Get(service, account string) ([]byte, error)
	Set(service, account string, value []byte) error
	Delete(service, account string) error
}
type mygoSecrets struct{}

func (mygoSecrets) Get(service, account string) ([]byte, error) {
	b, e := mygo.Secrets.Service(service).Get(account)
	if errors.Is(e, mygo.ErrSecretNotFound) {
		return nil, ErrNotFound
	}
	if e != nil {
		return nil, ErrKeyring
	}
	return b, nil
}
func (mygoSecrets) Set(service, account string, b []byte) error {
	if mygo.Secrets.Service(service).Set(account, b) != nil {
		return ErrKeyring
	}
	return nil
}
func (mygoSecrets) Delete(service, account string) error {
	if mygo.Secrets.Service(service).Delete(account) != nil {
		return ErrKeyring
	}
	return nil
}

// legacySecrets accesses GPUI's *attributes*, not a guessed service/account
// mapping. GPUI Linux uses label hoyo-center-account, url=<URL>, username=mihoyo-cn.
// secret-tool supplies the Secret Service integration without invoking a shell.
// Commands run only when the GUI explicitly calls a Vault method, never at init.
type legacySecrets struct{}

func (legacySecrets) Get(service, account string) ([]byte, error) {
	if runtime.GOOS != "linux" {
		return nil, ErrNotFound
	}
	return legacyCommand("lookup", "url", service, "username", account)
}
func (legacySecrets) Delete(service, account string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	_, e := legacyCommand("clear", "url", service, "username", account)
	if errors.Is(e, ErrNotFound) {
		return nil
	}
	return e
}
func legacyCommand(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "secret-tool", args...)
	// Neither stderr nor stdout is surfaced as an error. Secrets never go in argv.
	var out bytes.Buffer
	cmd.Stdout = &out
	e := cmd.Run()
	if e != nil {
		var exit *exec.ExitError
		if errors.As(e, &exit) && exit.ExitCode() == 1 && ctx.Err() == nil {
			return nil, ErrNotFound
		}
		return nil, ErrKeyring
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

type legacyStore interface {
	Get(string, string) ([]byte, error)
	Delete(string, string) error
}

// Vault serializes writes and checks the other authorization before replacing an
// entry. Keep one Vault per GUI process. Polling never writes credentials.
type Vault struct {
	mu     sync.Mutex
	store  SecretStore
	legacy legacyStore
}

func NewVault() *Vault { return &Vault{store: mygoSecrets{}, legacy: legacySecrets{}} }

// NewVaultWithStore injects a system keyring implementation (or an in-memory test
// store). It disables legacy discovery; it must not be used as a file fallback.
func NewVaultWithStore(store SecretStore) *Vault { return &Vault{store: store} }
func (v *Vault) read(service string) ([]byte, error) {
	if v == nil || v.store == nil {
		return nil, ErrKeyring
	}
	b, e := v.store.Get(service, KeyringAccount)
	if errors.Is(e, ErrNotFound) && v.legacy != nil {
		return v.legacy.Get(service, KeyringAccount)
	}
	if e != nil && !errors.Is(e, ErrNotFound) {
		return nil, ErrKeyring
	}
	return b, e
}
func makeHeaderCookies(cookie string) http.Header {
	h := make(http.Header)
	for _, part := range strings.Split(cookie, ";") {
		h.Add("Set-Cookie", strings.TrimSpace(part))
	}
	return h
}
func (v *Vault) web() (*Credential, error) {
	b, e := v.read(WebKeyring)
	if e != nil {
		return nil, e
	}
	var data struct {
		Aid    string `json:"aid"`
		Cookie string `json:"cookie"`
	}
	if decode(b, &data) != nil {
		return nil, ErrCredentials
	}
	// Parse with the same allow-list and identity validation as official QR cookies.
	h := makeHeaderCookies(data.Cookie)
	c, e := webCredential(h, Object{"aid": data.Aid})
	if e != nil {
		return nil, e
	}
	return c, nil
}
func (v *Vault) app() (*Session, error) {
	b, e := v.read(AppKeyring)
	if e != nil {
		return nil, e
	}
	var data struct {
		Aid    string `json:"aid"`
		Mid    string `json:"mid"`
		Token  string `json:"token"`
		Device string `json:"device"`
	}
	if decode(b, &data) != nil {
		return nil, ErrCredentials
	}
	s := &Session{aid: data.Aid, mid: data.Mid, token: data.Token, device: data.Device}
	if !validSession(s) {
		return nil, ErrCredentials
	}
	return s, nil
}

// Load restores both authorizations, refusing inconsistent legacy accounts.
// Missing entries are returned as nil, not as errors; keyring failures are errors.
func (v *Vault) Load() (web *Credential, app *Session, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	web, e := v.web()
	if e != nil && !errors.Is(e, ErrNotFound) {
		return nil, nil, e
	}
	app, e = v.app()
	if e != nil && !errors.Is(e, ErrNotFound) {
		return nil, nil, e
	}
	if web != nil && app != nil && web.aid != app.aid {
		return nil, nil, ErrAccountMismatch
	}
	return web, app, nil
}
func (v *Vault) SaveWeb(c *Credential) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if c == nil {
		return ErrCredentials
	}
	checked, e := webCredential(makeHeaderCookies(c.cookie), Object{"aid": c.aid})
	if e != nil {
		return e
	}
	s, e := v.app()
	if e != nil && !errors.Is(e, ErrNotFound) {
		return e
	}
	if s != nil && s.aid != c.aid {
		return ErrAccountMismatch
	}
	b, _ := jsonBody(Object{"aid": checked.aid, "cookie": checked.cookie})
	if v.store.Set(WebKeyring, KeyringAccount, b) != nil {
		return ErrKeyring
	}
	return nil
}
func (v *Vault) SaveApp(s *Session) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !validSession(s) {
		return ErrCredentials
	}
	c, e := v.web()
	if e != nil && !errors.Is(e, ErrNotFound) {
		return e
	}
	if c != nil && c.aid != s.aid {
		return ErrAccountMismatch
	}
	b, _ := jsonBody(Object{"aid": s.aid, "mid": s.mid, "token": s.token, "device": s.device})
	if v.store.Set(AppKeyring, KeyringAccount, b) != nil {
		return ErrKeyring
	}
	return nil
}

// ForgetWeb/ForgetApp delete only their own local keyring entries, including the
// legacy GPUI entry, without claiming server-side revocation or deleting history.
func (v *Vault) ForgetWeb() error { return v.forget(WebKeyring) }
func (v *Vault) ForgetApp() error { return v.forget(AppKeyring) }
func (v *Vault) forget(service string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	// Delete legacy first: failure cannot resurrect it after deleting the new entry.
	if v.legacy != nil {
		if e := v.legacy.Delete(service, KeyringAccount); e != nil {
			return ErrKeyring
		}
	}
	if service == AppKeyring && v.store != nil {
		if err := v.store.Delete(recordKeyring, KeyringAccount); err != nil && !errors.Is(err, ErrNotFound) {
			return ErrKeyring
		}
	}
	if v.store == nil || v.store.Delete(service, KeyringAccount) != nil {
		return ErrKeyring
	}
	return nil
}
