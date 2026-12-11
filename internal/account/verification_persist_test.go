package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A completed proof is persisted to the system keyring and reused by the next
// official request after a restart; the official service decides validity.
func TestVerificationProofPersistedAcrossRestart(t *testing.T) {
	store := &memorySecrets{data: map[string][]byte{}}
	reject := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "verifyVerification") || strings.Contains(r.URL.Path, "verifyGeetest") {
			respond(w, Object{"challenge": "official-proof"})
			return
		}
		if reject || r.Header.Get("x-rpc-challenge") != "official-proof" {
			w.Header().Set("x-trace-id", "trace-test")
			_ = json.NewEncoder(w).Encode(Object{"retcode": 1034, "data": Object{}})
			return
		}
		respond(w, Object{})
	}))
	defer srv.Close()

	c := NewClientWithVault(NewVaultWithStore(store))
	c.recordHost = srv.URL
	role := testRole("hk4e_cn")

	// The first official request is gated.
	_, err := c.recordQuery(context.Background(), "cookie-a", role, "note", "GET", nil, false)
	var gate *VerificationRequired
	require(t, errors.As(err, &gate), "missing verification gate")

	_, err = c.CompleteVerification(context.Background(), &Verification{request: gate, expires: time.Now().Add(time.Minute)}, VerificationAnswer{"lot", "output", "pass", "time"})
	noError(t, err)

	// The proof is persisted with its full scope.
	raw, err := store.Get(verificationKeyring, KeyringAccount)
	noError(t, err)
	var entry verificationProofEntry
	noError(t, json.Unmarshal(raw, &entry))
	require(t, entry.Challenge == "official-proof", "challenge lost")
	require(t, entry.Cookie == "cookie-a" && entry.UID == "100" && entry.Biz == "hk4e_cn" && entry.Region == "prod_gf_cn", "scope lost")
	require(t, entry.Service != "", "service lost")

	// After a restart, the next official request reuses the persisted proof.
	restored := NewClientWithVault(NewVaultWithStore(store))
	restored.recordHost = srv.URL
	_, err = restored.recordQuery(context.Background(), "cookie-a", role, "note", "GET", nil, false)
	noError(t, err)

	// Scope isolation survives the restart.
	for _, tt := range []struct {
		name   string
		cookie string
		role   Role
	}{
		{"other account", "cookie-b", role},
		{"other uid", "cookie-a", Role{GameBiz: "hk4e_cn", GameUID: "101", Region: role.Region}},
		{"other region", "cookie-a", Role{GameBiz: "hk4e_cn", GameUID: role.GameUID, Region: "other"}},
		{"other game", "cookie-a", testRole("hkrpg_cn")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := restored.recordQuery(context.Background(), tt.cookie, tt.role, "note", "GET", nil, false)
			var e *VerificationRequired
			require(t, errors.As(err, &e), "persisted proof escaped scope")
		})
	}

	// The official service decides validity: a rejected proof re-gates.
	reject = true
	_, err = restored.recordQuery(context.Background(), "cookie-a", role, "note", "GET", nil, false)
	require(t, errors.As(err, &gate), "rejected persisted proof did not re-gate")

	// Forgetting the account deletes the persisted proof.
	noError(t, restored.recordVault.ForgetVerification())
	_, err = store.Get(verificationKeyring, KeyringAccount)
	require(t, errors.Is(err, ErrNotFound), "proof survived forget")
}

// A keyring write failure never fails the verification itself.
func TestVerificationProofPersistBestEffort(t *testing.T) {
	store := &failProofWriteStore{&memorySecrets{data: map[string][]byte{}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "verifyVerification") || strings.Contains(r.URL.Path, "verifyGeetest") {
			respond(w, Object{"challenge": "official-proof"})
			return
		}
		if r.Header.Get("x-rpc-challenge") != "official-proof" {
			w.Header().Set("x-trace-id", "trace-test")
			_ = json.NewEncoder(w).Encode(Object{"retcode": 1034, "data": Object{}})
			return
		}
		respond(w, Object{})
	}))
	defer srv.Close()

	c := NewClientWithVault(NewVaultWithStore(store))
	c.recordHost = srv.URL
	role := testRole("hk4e_cn")
	_, err := c.recordQuery(context.Background(), "cookie-a", role, "note", "GET", nil, false)
	var gate *VerificationRequired
	require(t, errors.As(err, &gate), "missing verification gate")
	verified, err := c.CompleteVerification(context.Background(), &Verification{request: gate, expires: time.Now().Add(time.Minute)}, VerificationAnswer{"lot", "output", "pass", "time"})
	noError(t, err)
	// The in-memory proof still works for the current run.
	_, err = c.recordQuery(verified, "cookie-a", role, "note", "GET", nil, false)
	noError(t, err)
}

type failProofWriteStore struct{ *memorySecrets }

func (s *failProofWriteStore) Set(service, account string, value []byte) error {
	if service == verificationKeyring {
		return errors.New("keyring unavailable")
	}
	return s.memorySecrets.Set(service, account, value)
}
