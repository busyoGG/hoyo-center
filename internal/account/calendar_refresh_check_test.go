package account

import (
	"context"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"os"
	"testing"
	"time"
)

func TestCalendarRefreshExistingCache(t *testing.T) {
	if os.Getenv("HOYO_CALENDAR_REFRESH_CHECK") != "1" {
		t.Skip("explicit read-only check")
	}
	web, session, err := NewVault().Load()
	if err != nil || session == nil {
		t.Fatal("existing authorization unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := NewClient()
	roles, err := c.AppRoles(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	store := ChronicleStore{Root: apppaths.Root() + "/state"}
	seen := map[string]bool{}
	for _, role := range roles {
		if len(BattleModes(role.GameBiz)) == 0 || seen[role.GameBiz] {
			continue
		}
		seen[role.GameBiz] = true
		snap, err := c.FetchChronicle(ctx, web, session, role, "calendar", false)
		if err != nil {
			t.Errorf("%s: %v", role.GameBiz, err)
			continue
		}
		icons := 0
		for _, item := range snap.Items {
			for _, e := range item.Entities {
				if e.Icon != "" {
					icons++
				}
			}
		}
		if icons == 0 {
			t.Errorf("%s: no official icons", role.GameBiz)
			continue
		}
		if err := store.Save(snap); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: items=%d official_icons=%d artwork_schema=%d", role.GameBiz, len(snap.Items), icons, snap.CalendarArtVersion)
	}
}
