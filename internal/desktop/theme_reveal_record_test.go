package desktop

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestThemeRevealRecord captures the appearance transition frame by frame so it
// can be assembled into a GIF. Guarded by HOYO_RECORD_THEME; frames are written
// to HOYO_DESKTOP_TEST_SCREENSHOTS. It renders offscreen, so it never touches a
// native window or the running app.
func TestThemeRevealRecord(t *testing.T) {
	if os.Getenv("HOYO_RECORD_THEME") == "" {
		t.Skip("theme recording disabled")
	}
	dir := os.Getenv("HOYO_DESKTOP_TEST_SCREENSHOTS")
	if dir == "" {
		t.Fatal("HOYO_DESKTOP_TEST_SCREENSHOTS required")
	}
	a := fixtureApp(t)
	a.theme.Mode = "dark"
	tt := ui.NewTester(func() { a.View() }, 1200, 1000)
	tt.Frame()
	recordTransition(t, tt, dir, "dark-to-light", "浅色")
	tt.Advance(time.Second)
	recordTransition(t, tt, dir, "light-to-dark", "深色")
}

// recordTransition clicks through the appearance dialog and captures the reveal
// every 50 ms across the 900 ms animation, plus a settled tail frame.
func recordTransition(t *testing.T, tt *ui.Tester, dir, name, choice string) {
	t.Helper()
	if err := tt.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(choice); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for i := 0; i <= 20; i++ {
		saveThemeFrame(t, fmt.Sprintf("%s-%02d", name, i), tt.Image())
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
}
