package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func recordSessionTestClient(t *testing.T, vault *Vault, exchanges *int) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/app/exchange") {
			t.Errorf("unexpected request path")
			w.WriteHeader(404)
			return
		}
		*exchanges++
		_ = json.NewEncoder(w).Encode(Object{"retcode": 0, "data": Object{"token": Object{"token_type": 4, "token": fmt.Sprintf("derived-cookie-%d", *exchanges)}, "user_info": Object{"aid": "123", "mid": "mid123"}}})
	}))
	t.Cleanup(server.Close)
	c := NewClientWithVault(vault)
	c.passport = server.URL
	return c
}
func TestRecordSessionReusesAcrossRequestsRestartAndSourceChange(t *testing.T) {
	s := testSession()
	store := &memorySecrets{data: map[string][]byte{}}
	vault := NewVaultWithStore(store)
	noError(t, vault.SaveApp(s))
	exchanges := 0
	c := recordSessionTestClient(t, vault, &exchanges)
	first, err := c.recordCookie(context.Background(), s)
	noError(t, err)
	second, err := c.recordCookie(context.Background(), s)
	noError(t, err)
	if first != second || exchanges != 1 {
		t.Fatal("repeated exchange in same process", exchanges)
	}
	// A new client with same service and independent vault instance simulates restart.
	restored := NewClientWithVault(NewVaultWithStore(store))
	restored.passport = c.passport
	third, err := restored.recordCookie(context.Background(), s)
	noError(t, err)
	if third != first || exchanges != 1 {
		t.Fatal("restart did not restore derived session")
	}
	changed := *s
	changed.token = "replacement-stoken"
	noError(t, vault.SaveApp(&changed))
	fresh := NewClientWithVault(vault)
	fresh.passport = c.passport
	next, err := fresh.recordCookie(context.Background(), &changed)
	noError(t, err)
	if next == first || exchanges != 2 {
		t.Fatal("source token change reused old session")
	}
	// Device and service identities are part of the binding, even for the same account.
	device := changed
	device.device = "another-device"
	if recordSessionBinding(&device, c.passport) == recordSessionBinding(&changed, c.passport) {
		t.Fatal("device binding missing")
	}
	if recordSessionBinding(&changed, c.passport+"/other") == recordSessionBinding(&changed, c.passport) {
		t.Fatal("service binding missing")
	}
	if strings.Contains(fmt.Sprintf("%+v %#v", recordSession{Cookie: first}, recordSession{Cookie: first}), "derived-cookie") {
		t.Fatal("format leaked cookie")
	}
}

func TestRecordSessionConcurrentQueriesExchangeOnce(t *testing.T) {
	exchanges := 0
	c := recordSessionTestClient(t, nil, &exchanges)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.recordCookie(context.Background(), testSession())
			if err != nil {
				t.Error("query failed", err)
			}
		}()
	}
	wg.Wait()
	if exchanges != 1 {
		t.Fatal("concurrent requests performed multiple exchanges", exchanges)
	}
}

func TestRecordSessionRejectsAuthButKeepsCaptchaAndNetworkErrors(t *testing.T) {
	for _, code := range []int{-100, -101, -10001, 1034, 10035, 500} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			s := testSession()
			store := &memorySecrets{data: map[string][]byte{}}
			vault := NewVaultWithStore(store)
			noError(t, vault.SaveApp(s))
			exchanges := 0
			c := recordSessionTestClient(t, vault, &exchanges)
			cookie, err := c.recordCookie(context.Background(), s)
			noError(t, err)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(Object{"retcode": code, "data": Object{}})
			}))
			defer server.Close()
			c.recordHost = server.URL
			_, err = c.recordQuery(context.Background(), cookie, Role{GameBiz: "hkrpg_cn", GameUID: "100", Region: "prod_gf_cn"}, "index", "GET", nil, false)
			if err == nil {
				t.Fatal("rejection swallowed")
			}
			_, err = c.recordCookie(context.Background(), s)
			noError(t, err)
			want := 1
			if code < 0 {
				want = 2
			}
			if exchanges != want {
				t.Fatal("wrong auth/verification classification", code, exchanges)
			}
		})
	}
}

func TestRecordSessionKeyringFailureAndLogout(t *testing.T) {
	s := testSession()
	store := &memorySecrets{data: map[string][]byte{}}
	vault := NewVaultWithStore(store)
	noError(t, vault.SaveApp(s))
	exchanges := 0
	c := recordSessionTestClient(t, vault, &exchanges)
	cookie, err := c.recordCookie(context.Background(), s)
	noError(t, err)
	binding := recordSessionBinding(s, c.passport)
	store.fail = true
	c.ClearRecordSessions()
	_, err = c.recordCookie(context.Background(), s)
	if !errors.Is(err, ErrKeyring) || strings.Contains(err.Error(), "unsafe") {
		t.Fatal("keyring failure not safe", err)
	}
	store.fail = false
	// Stale invalidation cannot delete a replacement token.
	noError(t, vault.saveRecordSession(s, recordSession{Binding: binding, Cookie: strings.Replace(cookie, "derived-cookie-1", "replacement-cookie", 1)}))
	noError(t, c.rejectRecordCookie(cookie))
	if _, err = vault.loadRecordSession(s, binding); err != nil {
		t.Fatal("stale rejection removed newer cookie", err)
	}
	noError(t, vault.ForgetApp())
	c.ClearRecordSessions()
	if _, ok := store.data[recordKeyring+"|"+KeyringAccount]; ok {
		t.Fatal("logout left derived credential")
	}
	// A late worker cannot persist credentials after logout.
	if err = vault.saveRecordSession(s, recordSession{Binding: binding, Cookie: cookie}); err == nil {
		t.Fatal("late worker resurrected credential")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c.recordCookie(cancelled, s)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancel ignored", err)
	}
}

func TestRecordSessionMalformedOrMismatchedEntryIsNotUsed(t *testing.T) {
	s := testSession()
	store := &memorySecrets{data: map[string][]byte{}}
	vault := NewVaultWithStore(store)
	noError(t, vault.SaveApp(s))
	exchanges := 0
	c := recordSessionTestClient(t, vault, &exchanges)
	store.data[recordKeyring+"|"+KeyringAccount] = []byte("bad JSON")
	cookie, err := c.recordCookie(context.Background(), s)
	noError(t, err)
	bad := strings.Replace(cookie, "account_id=123", "account_id=999", 1)
	if validRecordCookie(bad, s) || validRecordCookie(cookie+"; cookie_token_v2=duplicate", s) {
		t.Fatal("invalid persisted cookie accepted")
	}
	wrong := *s
	wrong.aid = "999"
	if _, err = vault.loadRecordSession(&wrong, recordSessionBinding(&wrong, c.passport)); err == nil {
		t.Fatal("different account loaded session")
	}
}

type failRecordWriteStore struct{ *memorySecrets }

func (s *failRecordWriteStore) Set(service, account string, value []byte) error {
	if service == recordKeyring {
		return errors.New("unsafe secret write error")
	}
	return s.memorySecrets.Set(service, account, value)
}
func TestRecordSessionWriteFailureHasNoMemoryFallback(t *testing.T) {
	store := &failRecordWriteStore{&memorySecrets{data: map[string][]byte{}}}
	vault := NewVaultWithStore(store)
	noError(t, vault.SaveApp(testSession()))
	exchanges := 0
	c := recordSessionTestClient(t, vault, &exchanges)
	_, err := c.recordCookie(context.Background(), testSession())
	if !errors.Is(err, ErrKeyring) || strings.Contains(err.Error(), "unsafe") {
		t.Fatal("unsafe or missing write failure", err)
	}
	if len(c.recordSessions) != 0 {
		t.Fatal("keyring failure fell back to memory")
	}
	if _, ok := store.data[recordKeyring+"|"+KeyringAccount]; ok {
		t.Fatal("failed write persisted credential")
	}
}

func TestRecordSessionLateExchangeCannotResurrectAfterLogout(t *testing.T) {
	store := &memorySecrets{data: map[string][]byte{}}
	vault := NewVaultWithStore(store)
	noError(t, vault.SaveApp(testSession()))
	started, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_ = json.NewEncoder(w).Encode(Object{"retcode": 0, "data": Object{"token": Object{"token_type": 4, "token": "late-cookie"}}})
	}))
	defer server.Close()
	c := NewClientWithVault(vault)
	c.passport = server.URL
	result := make(chan error, 1)
	go func() { _, err := c.recordCookie(context.Background(), testSession()); result <- err }()
	<-started
	noError(t, vault.ForgetApp())
	close(release)
	if err := <-result; err == nil {
		t.Fatal("late exchange survived logout")
	}
	if _, ok := store.data[recordKeyring+"|"+KeyringAccount]; ok {
		t.Fatal("late worker restored credential")
	}
	if len(c.recordSessions) != 0 {
		t.Fatal("late worker retained session in memory")
	}
}
