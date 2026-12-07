package desktop

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCalendarCardsPreview(t *testing.T) {
	out := os.Getenv("HOYO_CALENDAR_PREVIEW")
	if out == "" {
		t.Skip("explicit preview")
	}
	raw, err := os.ReadFile(filepath.Join(apppaths.Root(), "state/chronicle-research/calendar-art-items.json"))
	if err != nil {
		t.Fatal(err)
	}
	var source map[string][]account.CalendarItem
	if err = json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	var chars, weapons, rewards []account.CalendarEntity
	for _, item := range source["hk4e_cn"] {
		for _, e := range item.Entities {
			if e.Kind == "角色" {
				chars = append(chars, e)
			} else if e.Kind == "装备" {
				weapons = append(weapons, e)
			}
		}
	}
	for _, item := range source["hkrpg_cn"] {
		if item.Kind != "banner" {
			rewards = append(rewards, item.Entities...)
		}
	}
	chars = chars[:2]
	weapons = weapons[:2]
	rewards = rewards[:2]
	gachaArt.Lock()
	for _, e := range append(append(chars, weapons...), rewards...) {
		b, err := os.ReadFile(filepath.Join(apppaths.Root(), "artwork", fmt.Sprintf("%x.img", sha256.Sum256([]byte(e.Icon)))))
		if err != nil {
			continue
		}
		img, _ := ui.DecodeBitmap(b)
		gachaArt.images[e.Icon] = img
	}
	gachaArt.Unlock()
	for i := range rewards {
		rewards[i].Quantity = "120"
	}
	now := time.Date(2026, 12, 6, 20, 0, 0, 0, time.FixedZone("CST", 8*3600))
	items := []account.CalendarItem{
		{Kind: "banner", Title: "角色活动祈愿 · 演示", Detail: "查看本期角色与活动时间", Start: now.Add(-7 * 24 * time.Hour).Unix(), End: now.Add(8 * 24 * time.Hour).Unix(), Entities: chars},
		{Kind: "event", Title: "限时奖励活动 · 演示", Detail: "完成活动挑战，获取活动奖励", Start: now.Add(-7 * 24 * time.Hour).Unix(), End: now.Add(18*time.Hour + 20*time.Minute).Unix(), Entities: rewards},
		{Kind: "banner", Title: "武器活动祈愿 · 演示", Start: now.Add(-7 * 24 * time.Hour).Unix(), End: now.Add(2*24*time.Hour + 3*time.Hour).Unix(), Entities: weapons},
		{Kind: "event", Title: "即将开放的版本活动 · 演示", Detail: "活动开放后可查看官方详情与参与方式", Start: now.Add(2 * 24 * time.Hour).Unix(), End: now.Add(14 * 24 * time.Hour).Unix()},
	}
	for _, dark := range []bool{true, false} {
		a := &App{}
		a.theme.Mode = "light"
		if dark {
			a.theme.Mode = "dark"
		}
		view := func(c *ui.Context) {
			a.colors(c)
			theme := *c.Theme()
			theme.SuperellipseCorners = true
			c.SetTheme(&theme)
			ui.Column(c).Fill().Padding(26).Gap(14).Background(theme.Background).Children(func() {
				ui.Text(c, "界面演示 · 图标来自官方 · 活动名称及时间为演示数据").FontSize(12).TextColor(theme.TextMuted)
				ui.Text(c, "卡池 · 活动").FontSize(26).Bold()
				ui.Text(c, "按结束时间从近到远排序").FontSize(12).TextColor(theme.TextMuted)
				ui.Row(c).Wrap().Gap(10).Children(func() {
					for _, s := range []struct{ label, color string }{{"24小时内", "#ff9ca7"}, {"3天内", "#f2c17a"}, {"3天以上", "#79daca"}, {"即将开始", "#b4a0f5"}} {
						color := ui.Hex(s.color)
						if !dark {
							color = map[string]ui.Color{"24小时内": ui.Hex("#bd3548"), "3天内": ui.Hex("#a86212"), "3天以上": ui.Hex("#157a70"), "即将开始": ui.Hex("#6751c4")}[s.label]
						}
						ui.Text(c, s.label).FontSize(11).Padding(5, 10).Radius(9).TextColor(color).Background(color.Alpha(.1))
					}
				})
				for _, item := range calendarByEnd(items) {
					a.calendarCard(c, item, now)
				}
			})
		}
		tt := ui.NewTester(view, 1100, 1100)
		name := "light"
		if dark {
			name = "dark"
		}
		os.MkdirAll(out, 0755)
		f, err := os.Create(filepath.Join(out, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
