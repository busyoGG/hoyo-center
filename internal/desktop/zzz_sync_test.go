package desktop

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
)

type zzzSyncFixture struct {
	accountClient
	calls                   []string
	failOfficial, failPulls bool
}

func (f *zzzSyncFixture) SyncZZZ(context.Context, *account.Credential, account.Role, *account.SnapshotStore) (*account.Snapshot, error) {
	f.calls = append(f.calls, "official")
	if f.failOfficial {
		return nil, errors.New("offline")
	}
	return &account.Snapshot{Index: account.Object{"total_gacha_count": 10}}, nil
}
func (f *zzzSyncFixture) SyncZZZPulls(_ context.Context, _ *account.Session, _ account.Role, _ *account.SnapshotStore, p func(int)) (*account.Snapshot, error) {
	f.calls = append(f.calls, "pulls")
	if f.failPulls {
		return nil, errors.New("offline")
	}
	p(1)
	return &account.Snapshot{Game: "zzz", Index: account.Object{"total_gacha_count": 10}, ImportedPools: []account.GenshinPool{{Type: "2", Records: []account.Object{{"id": "1"}}}}}, nil
}
func TestZZZSingleSyncProcessesBothSources(t *testing.T) {
	web, session := accountFixtureCredentials(t)
	for _, mode := range []string{"both", "official-only", "official-fails", "pulls-fail"} {
		t.Run(mode, func(t *testing.T) {
			f := &zzzSyncFixture{failOfficial: mode == "official-fails", failPulls: mode == "pulls-fail"}
			auth := session
			if mode == "official-only" {
				auth = nil
			}
			progress := 0
			snap, msg := syncZZZRecords(context.Background(), f, web, auth, account.Role{}, nil, func(n int) { progress = n })
			wantCalls := "official,pulls"
			if mode == "official-only" {
				wantCalls = "official"
			}
			if strings.Join(f.calls, ",") != wantCalls || snap == nil {
				t.Fatalf("sources not processed: %v %s", f.calls, msg)
			}
			switch mode {
			case "both":
				if progress != 1 || !strings.Contains(msg, "官方统计已同步") || !strings.Contains(msg, "逐抽已同步") {
					t.Fatal(msg)
				}
			case "official-only":
				if !strings.Contains(msg, "需要 App 授权") {
					t.Fatal(msg)
				}
			case "official-fails":
				if !strings.Contains(msg, "官方统计未同步") || !strings.Contains(msg, "逐抽已同步") {
					t.Fatal(msg)
				}
			case "pulls-fail":
				if !strings.Contains(msg, "官方统计已同步") || !strings.Contains(msg, "逐抽未同步") {
					t.Fatal(msg)
				}
			}
		})
	}
}
