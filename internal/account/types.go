// Package account implements CN web login, opt-in App authorization and official
// gacha statistics. It never launches games and never logs network responses.
package account

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

const (
	WebKeyring     = "https://hoyo-center.local/accounts/mihoyo-cn"
	AppKeyring     = "https://hoyo-center.local/accounts/gacha-cn"
	KeyringAccount = "mihoyo-cn"
)

var (
	ErrConsent         = errors.New("App SToken authorization requires explicit account-level consent")
	ErrAccountMismatch = errors.New("authorized account does not match the current account")
	ErrRoleMismatch    = errors.New("official role or record UID does not match the selected role")
	ErrInvalidResponse = errors.New("official response is incomplete or invalid")
	ErrCredentials     = errors.New("credentials missing or invalid; authorize again")
	ErrKeyring         = errors.New("system keyring unavailable; no file fallback is permitted")
	ErrNotFound        = errors.New("not found")
	ErrSnapshot        = errors.New("local statistics snapshot is invalid")
)

// APIError contains only a locally generated operation name and numeric codes.
// Raw server messages, request URLs and underlying transport errors are discarded.
type APIError struct {
	Operation        string
	Code, HTTPStatus int
}

func (e *APIError) Error() string {
	if e.HTTPStatus != 0 {
		return fmt.Sprintf("%s: official service HTTP %d", e.Operation, e.HTTPStatus)
	}
	if e.Code == -100 || e.Code == -101 || e.Code == -10001 {
		return fmt.Sprintf("%s: authorization rejected (code %d)", e.Operation, e.Code)
	}
	return fmt.Sprintf("%s: official service rejected request (code %d)", e.Operation, e.Code)
}

// Credential is an opaque web Cookie Token. Only Vault can serialize its secret.
type Credential struct{ aid, cookie string }

func (c *Credential) AccountID() string {
	if c == nil {
		return ""
	}
	return c.aid
}
func (Credential) String() string                { return "Credential([redacted])" }
func (Credential) GoString() string              { return "Credential([redacted])" }
func (*Credential) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

// Session is an opaque, explicitly authorized App SToken, not a read-only token.
type Session struct{ aid, mid, token, device string }

func (s *Session) AccountID() string {
	if s == nil {
		return ""
	}
	return s.aid
}
func (Session) String() string                { return "Session([redacted])" }
func (Session) GoString() string              { return "Session([redacted])" }
func (*Session) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

type Role struct {
	GameBiz    string `json:"game_biz,omitempty"`
	GameUID    string `json:"game_uid"`
	Region     string `json:"region"`
	Nickname   string `json:"nickname"`
	RegionName string `json:"region_name"`
}

func sameRole(a, b Role) bool {
	return a.GameUID == b.GameUID && a.Region == b.Region && a.GameBiz == b.GameBiz
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
var digits = regexp.MustCompile(`^[0-9]+$`)

func validRole(r Role) bool { return digits.MatchString(r.GameUID) && identifier.MatchString(r.Region) }

type QRStatus string

const (
	Waiting   QRStatus = "waiting"
	Scanned   QRStatus = "scanned"
	Confirmed QRStatus = "confirmed"
	Expired   QRStatus = "expired"
	Cancelled QRStatus = "cancelled"
)

// QR is opaque except for URL(), which is intended only for rendering a QR code.
type QR struct {
	url, ticket, device, expected string
	app                           bool
}

func (q *QR) URL() string {
	if q == nil {
		return ""
	}
	return q.url
}
func (QR) String() string                { return "QR([redacted])" }
func (QR) GoString() string              { return "QR([redacted])" }
func (*QR) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

type WebPoll struct {
	Status     QRStatus
	Credential *Credential
}
type AppPoll struct {
	Status  QRStatus
	Session *Session
}

// Object preserves official field types and integer identifiers using json.Number.
// It is used only for statistics, never for credential-bearing responses.
type Object map[string]any

func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case int:
		return strconv.Itoa(x)
	case uint32:
		return strconv.FormatUint(uint64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case int64:
		return strconv.FormatInt(x, 10)
	}
	return ""
}
func object(v any) Object {
	switch x := v.(type) {
	case map[string]any:
		return Object(x)
	case Object:
		return x
	}
	return nil
}
func array(v any) []any   { a, _ := v.([]any); return a }
func number(v any) int    { n, _ := strconv.Atoi(text(v)); return n }
func nonempty(v any) bool { return text(v) != "" }
