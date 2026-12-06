package desktop

import (
	"context"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
)

func TestChronicleRefreshCacheAndGeneration(t *testing.T) {
	a, g := chronicleFixture(t)
	v := &g.chronicle
	r, _ := g.role()
	key, identity, aid := v.key(), v.identity, chronicleAccountID(a.accountState(), "nap")
	old := v.cache[key]
	if e := a.chronicleStore().Save(old); e != nil {
		t.Fatal(e)
	}
	_, gen := v.action.begin(context.Background())
	a.acceptChronicle("nap", r, aid, identity, key, gen, nil, &account.APIError{Code: 1034}, nil)
	if v.cache[key] != old || v.action.busy || v.messages[key] == "" {
		t.Fatal("verification gate discarded snapshot")
	}
	loaded, e := a.chronicleStore().Load(aid, r, old.Section, false)
	if e != nil || len(loaded.Seasons) != len(old.Seasons) {
		t.Fatal("disk cache changed")
	}
	_, oldGen := v.action.begin(context.Background())
	a.resetChronicle("nap")
	a.selectChronicleRole("nap")
	v = &g.chronicle
	_, newGen := v.action.begin(context.Background())
	if newGen == oldGen {
		t.Fatal("generation reused")
	}
	a.acceptChronicle("nap", r, aid, identity, key, oldGen, old, nil, nil)
	if !v.action.busy {
		t.Fatal("late response consumed new request")
	}
	a.acceptChronicle("nap", r, aid, identity, key, newGen, old, nil, nil)
	if v.cache[key] != old || v.action.busy {
		t.Fatal("valid response not applied")
	}
}
