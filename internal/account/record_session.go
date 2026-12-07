package account

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const recordKeyring = "https://hoyo-center.local/accounts/record-session-cn"

// A derived Cookie Token is a login session, not a CAPTCHA exemption. No local
// expiration is invented: the official service can reject it at any time.
type recordSession struct {
	Binding string `json:"binding"`
	Cookie  string `json:"cookie"`
}

func (recordSession) String() string   { return "recordSession([redacted])" }
func (recordSession) GoString() string { return "recordSession([redacted])" }

func recordSessionBinding(s *Session, service string) string {
	// Bind to source authorization and stable device, not just public account ID.
	b, _ := jsonBody([]string{service, s.aid, s.mid, s.token, s.device})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// NewClientWithVault enables system-keyring persistence. No plaintext fallback.
func NewClientWithVault(v *Vault) *Client {
	c := NewClient()
	c.recordVault = v
	return c
}

func (c *Client) recordCookie(ctx context.Context, s *Session) (string, error) {
	if !validSession(s) {
		return "", ErrCredentials
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	binding := recordSessionBinding(s, c.passport)
	c.recordMu.Lock()
	defer c.recordMu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if entry, ok := c.recordSessions[binding]; ok {
		return entry.Cookie, nil
	}
	if c.recordVault != nil {
		entry, err := c.recordVault.loadRecordSession(s, binding)
		if err == nil {
			if c.recordSessions == nil {
				c.recordSessions = map[string]recordSession{}
			}
			c.recordSessions[binding] = entry
			return entry.Cookie, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return "", err
		}
	}
	cookie, err := c.exchangeRecordCookie(ctx, s)
	if err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	entry := recordSession{Binding: binding, Cookie: cookie}
	if c.recordVault != nil {
		if err = c.recordVault.saveRecordSession(s, entry); err != nil {
			return "", err
		}
	}
	if c.recordSessions == nil {
		c.recordSessions = map[string]recordSession{}
	}
	c.recordSessions[binding] = entry
	return cookie, nil
}

func sameSession(a, b *Session) bool {
	return validSession(a) && validSession(b) && a.aid == b.aid && a.mid == b.mid && a.token == b.token && a.device == b.device
}
func validRecordCookie(cookie string, s *Session) bool {
	fields := map[string]string{}
	for _, part := range strings.Split(cookie, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || !safeCookie(v) || fields[k] != "" {
			return false
		}
		fields[k] = v
	}
	return len(fields) == 5 && fields["account_id"] == s.aid && fields["account_id_v2"] == s.aid && fields["ltmid_v2"] == s.mid && fields["account_mid_v2"] == s.mid && safeCookie(fields["cookie_token_v2"])
}
func (v *Vault) loadRecordSession(s *Session, binding string) (recordSession, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.store == nil {
		return recordSession{}, ErrKeyring
	}
	current, err := v.app()
	if err != nil {
		return recordSession{}, err
	}
	if !sameSession(current, s) {
		return recordSession{}, ErrCredentials
	}
	raw, err := v.store.Get(recordKeyring, KeyringAccount)
	if errors.Is(err, ErrNotFound) {
		return recordSession{}, ErrNotFound
	}
	if err != nil {
		return recordSession{}, ErrKeyring
	}
	var entry recordSession
	if decode(raw, &entry) != nil || entry.Binding != binding || !validRecordCookie(entry.Cookie, s) {
		return recordSession{}, ErrNotFound
	}
	return entry, nil
}
func (v *Vault) saveRecordSession(s *Session, entry recordSession) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.store == nil {
		return ErrKeyring
	}
	current, err := v.app()
	if err != nil {
		return err
	}
	if !sameSession(current, s) {
		return ErrCredentials
	} // Do not resurrect after logout/relogin.
	raw, err := jsonBody(entry)
	if err != nil {
		return ErrCredentials
	}
	if v.store.Set(recordKeyring, KeyringAccount, raw) != nil {
		return ErrKeyring
	}
	return nil
}
func recordAuthorizationRejected(err error) bool {
	var api *APIError
	return errors.As(err, &api) && (api.Code == -100 || api.Code == -101 || api.Code == -10001)
}

// A CAPTCHA is not an auth failure. Invalidation never retries a request and
// only clears the exact rejected cookie, avoiding races with a newly signed one.
func (c *Client) rejectRecordCookie(cookie string) error {
	c.recordMu.Lock()
	defer c.recordMu.Unlock()
	for key, entry := range c.recordSessions {
		if entry.Cookie == cookie {
			delete(c.recordSessions, key)
		}
	}
	if c.recordVault == nil {
		return nil
	}
	v := c.recordVault
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.store == nil {
		return ErrKeyring
	}
	raw, err := v.store.Get(recordKeyring, KeyringAccount)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return ErrKeyring
	}
	var entry recordSession
	if decode(raw, &entry) != nil || entry.Cookie != cookie {
		return nil
	}
	if err = v.store.Delete(recordKeyring, KeyringAccount); err != nil && !errors.Is(err, ErrNotFound) {
		return ErrKeyring
	}
	return nil
}

// ClearRecordSessions drops process memory; Vault handles durable revocation.
func (c *Client) ClearRecordSessions() {
	c.recordMu.Lock()
	defer c.recordMu.Unlock()
	c.recordSessions = nil
}

var _ fmt.Stringer = recordSession{}
