package desktop

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	photos "github.com/busyoGG/hoyo-center/internal/screenshots"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Run separately under Xvfb: no real clipboard or game screenshot is modified.
func TestMain(m *testing.M) {
	if os.Getenv("HOYO_SCREENSHOTS_NATIVE") == "" {
		os.Exit(m.Run())
	}
	result := make(chan int, 1)
	go func() { result <- m.Run() }()
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(<-result)
}
func TestScreenshotsNativeIntegration(t *testing.T) {
	if os.Getenv("HOYO_SCREENSHOTS_NATIVE") == "" {
		t.Skip("native opt-in")
	}
	a, _ := screenshotFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	dir := filepath.Join(home, "screenshots")
	os.MkdirAll(dir, 0700)
	src := filepath.Join(dir, "temporary-landscape.png")
	f, _ := os.Create(src)
	png.Encode(f, demoScreenshot())
	f.Close()
	before, _ := os.ReadFile(src)
	photos.SetDirectory(screenshotSettingsPath(), "hk4e", dir)
	mygo.App.SetName("Hoyo Screenshot Test")
	mygo.App.SetPath(mygo.PathUserData, filepath.Join(home, "app"))
	done := make(chan error, 1)
	mygo.App.WhenReady(func() {
		a.openScreenshotViewer("hk4e", src)
		go func() {
			finish := func(err error) { done <- err; mygo.RunOnMain(func() { mygo.App.Quit() }) }
			var v *screenshotViewer
			// Also exercise the production copy action in a live native window.
			mygo.RunOnMain(func() {
				v = &screenshotViewer{a: a, code: "hk4e", path: src, bitmap: ui.NewBitmap(demoScreenshot()), zoom: 1}
				v.win = mygo.NewWindow(mygo.WindowOptions{Title: "截图操作测试", Width: 900, Height: 650, Content: ui.View(v.view)})
				v.win.Show()
				v.action("copy")
			})
			ready := false
			for i := 0; i < 150; i++ {
				time.Sleep(20 * time.Millisecond)
				mygo.RunOnMain(func() { ready = !v.busy })
				if ready {
					break
				}
			}
			if !ready {
				finish(fmt.Errorf("copy action timed out"))
				return
			}
			var status, copyErr string
			mygo.RunOnMain(func() { status = v.status; copyErr = v.err })
			if copyErr != "" {
				finish(fmt.Errorf("copy: %s", copyErr))
				return
			}
			// Independent X11 receiver requests the image exactly as another app does.
			b, err := exec.Command("xclip", "-selection", "clipboard", "-t", "image/png", "-o").Output()
			if err != nil {
				finish(err)
				return
			}
			img, err := png.Decode(bytes.NewReader(b))
			if err != nil || img.Bounds().Dx() != 1200 {
				finish(fmt.Errorf("clipboard PNG: %v", err))
				return
			}
			data, err := mygo.Clipboard.Read(transfer.PNG)
			if err != nil {
				finish(err)
				return
			}
			received, err := data.Read(transfer.PNG)
			if err != nil || len(received) == 0 {
				finish(fmt.Errorf("clipboard native read: %v", err))
				return
			}
			dst := filepath.Join(home, "saved.png")
			saved, err := saveScreenshot(src, dst, func() bool { return true })
			copied, _ := os.ReadFile(dst)
			if err != nil || !saved || !bytes.Equal(copied, before) {
				finish(fmt.Errorf("save mismatch: %v", err))
				return
			}
			deleted, err := deleteScreenshot(src, func() bool { return false }, mygo.Shell.TrashItem)
			if deleted || err != nil {
				finish(fmt.Errorf("cancel: %v", err))
				return
			}
			deleted, err = deleteScreenshot(src, func() bool { return true }, mygo.Shell.TrashItem)
			if !deleted || err != nil {
				finish(fmt.Errorf("trash: %v", err))
				return
			}
			if _, err = os.Stat(src); !os.IsNotExist(err) {
				finish(fmt.Errorf("file not removed from folder: %v", err))
				return
			}
			trashFiles, _ := filepath.Glob(filepath.Join(home, ".local", "share", "Trash", "files", "*"))
			found := false
			for _, p := range trashFiles {
				b, _ := os.ReadFile(p)
				if bytes.Equal(b, before) {
					found = true
				}
			}
			if !found {
				finish(fmt.Errorf("temporary photo not found intact in trash"))
				return
			}
			mygo.RunOnMain(func() { a.refreshScreenshots("hk4e", 0) })
			count := -1
			for i := 0; i < 100; i++ {
				time.Sleep(20 * time.Millisecond)
				mygo.RunOnMain(func() {
					s := a.screenshotState("hk4e")
					if !s.busy {
						count = len(s.files)
					}
				})
				if count >= 0 {
					break
				}
			}
			if count != 0 {
				finish(fmt.Errorf("list did not update after trash: %d", count))
				return
			}
			fmt.Println("NATIVE_PROOF:", status, "; independent xclip received 1200x720 PNG; save bytes identical; cancel preserves; trash contains intact image; gallery refreshed to zero")
			finish(nil)
		}()
	})

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
