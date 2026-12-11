package account

import (
	"context"
	"os"
	"testing"
	"time"
)

// Explicitly opt in to a real, read-only request with the existing keyring login.
// No credentials, identity, response body or actual amounts are printed.
func TestProbeResourceSource(t *testing.T) {
	if os.Getenv("HOYO_RESOURCE_PROBE") != "1" {
		t.Skip("explicit live probe only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	web, _, e := NewVault().Load()
	if e != nil {
		t.Fatal("keyring unavailable")
	}
	if web == nil {
		t.Fatal("no existing web login")
	}
	c := NewClient()
	roles, e := c.WebRoles(ctx, web)
	if e != nil {
		t.Fatal("role lookup", e)
	}
	tested := 0
	for _, r := range roles {
		if r.GameBiz != "nap_cn" {
			continue
		}
		b, e := c.FetchZZZResources(ctx, web, r)
		if e != nil {
			t.Fatal("read-only balance query", e)
		}
		for _, d := range ZZZResources() {
			_, ok := b.Amounts[d.Key]
			t.Log("balance field", d.Key, "present", ok)
			if !ok {
				t.Fatal("missing balance field", d.Key)
			}
		}
		store := ResourceStore{Root: t.TempDir()}
		if e = store.Save(b); e != nil {
			t.Fatal(e)
		}
		loaded, e := store.Load(web.AccountID(), r)
		if e != nil || len(loaded.Amounts) != len(b.Amounts) {
			t.Fatal("cache round trip failed")
		}
		tested++
	}
	if tested == 0 {
		t.Fatal("no bound ZZZ role")
	}
	t.Log("read-only live query and isolated cache round trip passed")
}
