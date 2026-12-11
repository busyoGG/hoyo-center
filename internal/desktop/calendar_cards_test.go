package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	s "github.com/egoist/mygo/style"
	"strings"
	"testing"
	"time"
)

func TestCalendarEndOrderAndUrgency(t *testing.T) {
	now := time.Unix(1800000000, 0)
	items := []account.CalendarItem{{ID: "unknown"}, {ID: "later", End: now.Unix() + 8*86400}, {ID: "soon", End: now.Unix() + 3600}, {ID: "past", End: now.Unix() - 60}, {ID: "tie", End: now.Unix() + 3600}}
	sorted := calendarByEnd(items)
	for i, id := range []string{"past", "soon", "tie", "later", "unknown"} {
		if sorted[i].ID != id {
			t.Fatal(sorted)
		}
	}
	if items[0].ID != "unknown" {
		t.Fatal("mutated snapshot")
	}
	for _, dark := range []bool{false, true} {
		colors := map[s.Color]bool{}
		for _, tc := range []struct {
			item  account.CalendarItem
			label string
		}{
			{account.CalendarItem{End: now.Unix() + 3600}, "即将结束"},
			{account.CalendarItem{End: now.Unix() + 2*86400}, "剩余 2 天"},
			{account.CalendarItem{End: now.Unix() + 8*86400}, "剩余 8 天"},
			{account.CalendarItem{Start: now.Unix() + 86400, End: now.Unix() + 10*86400}, "即将开始"},
			{account.CalendarItem{End: now.Unix() - 1}, "已结束"},
		} {
			got := calendarDeadline(tc.item, now, dark)
			if !strings.Contains(got.label, tc.label) {
				t.Fatal(got.label)
			}
			key := got.color
			if colors[key] {
				t.Fatal("urgency colors repeat")
			}
			colors[key] = true
		}
	}
}
