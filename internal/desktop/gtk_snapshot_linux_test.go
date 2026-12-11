//go:build linux

package desktop

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestGtkWindowThemeRevealResize(t *testing.T) {
	if os.Getenv("HOYO_SCREENSHOTS_NATIVE") == "" {
		t.Skip("native window required")
	}
	a := fixtureApp(t)
	a.theme.Mode = "dark"
	done := make(chan error, 1)
	mygo.App.WhenReady(func() {
		a.Window = mygo.NewWindow(mygo.WindowOptions{Title: "GTK theme reveal resize", Width: 1200, Height: 1000, Content: ui.View(a.View)})
		a.Window.Show()
		go func() {
			time.Sleep(400 * time.Millisecond)
			var before *image.RGBA
			var err error
			mygo.RunOnMain(func() { before, err = captureGtkWindow(a.Window.NativeHandle()) })
			if err == nil && (before.Bounds().Dx() < 1000 || before.Bounds().Dy() < 800) {
				err = fmt.Errorf("unexpected snapshot dimensions %v", before.Bounds())
			}
			mygo.RunOnMain(func() {
				if err == nil {
					a.revealAppearance("light")
				}
			})
			time.Sleep(100 * time.Millisecond)
			var mid *image.RGBA
			mygo.RunOnMain(func() {
				if err == nil && a.theme.Mode != "light" {
					err = fmt.Errorf("theme change did not start")
				}
				if err == nil {
					mid, err = captureGtkWindow(a.Window.NativeHandle())
				}
			})
			if err == nil && !hasImageDifference(before, mid) {
				err = fmt.Errorf("in-progress reveal did not change rendered pixels")
			}
			time.Sleep(950 * time.Millisecond)
			mygo.RunOnMain(func() {
				var light *image.RGBA
				if err == nil {
					light, err = captureGtkWindow(a.Window.NativeHandle())
				}
				if err == nil && !hasImageDifference(before, light) {
					err = fmt.Errorf("final light theme rendered identically to dark")
				}
				if err == nil {
					gtkWindowResize(a.Window.NativeHandle(), 960, 720)
				}
			})
			if err == nil {
				time.Sleep(200 * time.Millisecond)
			}
			mygo.RunOnMain(func() {
				if err == nil {
					resized, resizeErr := captureGtkWindow(a.Window.NativeHandle())
					if resizeErr != nil {
						err = resizeErr
					} else if resized.Bounds().Dx() == before.Bounds().Dx() && resized.Bounds().Dy() == before.Bounds().Dy() {
						err = fmt.Errorf("GTK window allocation did not change after resize: %v", resized.Bounds())
					}
				}
				done <- err
				mygo.App.Quit()
			})
		}()
	})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func hasImageDifference(a, b *image.RGBA) bool {
	if a.Bounds() != b.Bounds() {
		return true
	}
	for y := 0; y < a.Bounds().Dy(); y += 7 {
		for x := 0; x < a.Bounds().Dx(); x += 7 {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return true
			}
		}
	}
	return false
}

func TestGtkWindowFocusScrollResize(t *testing.T) {
	if os.Getenv("HOYO_SCREENSHOTS_NATIVE") == "" {
		t.Skip("native window required")
	}
	input := ui.NewSignal("")
	scroll := ui.NewScrollState()
	done := make(chan error, 1)
	var win *mygo.Window
	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{Title: "GTK focus scroll resize", Width: 520, Height: 420, Content: ui.View(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(4)).Children(func() {
				ui.TextInput(input).Label("焦点输入").Style(style.Width(style.Fill), style.Height(48))
				ui.ScrollView().TrackScroll(scroll).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
					ui.Column().Style(style.Width(style.Fill)).Children(func() {
						for i := 0; i < 40; i++ {
							ui.Text(fmt.Sprintf("滚动项目 %02d", i)).Style(style.Height(38))
						}
					})
				})
			})
		})})
		win.Show()
		go func() {
			time.Sleep(350 * time.Millisecond)
			id, err := exec.Command("xdotool", "search", "--onlyvisible", "--name", "GTK focus scroll resize").Output()
			if err == nil {
				ids := string(id)
				if len(ids) == 0 {
					err = fmt.Errorf("native window not found")
				} else {
					fields := strings.Fields(ids)
					if len(fields) == 0 {
						err = fmt.Errorf("native window id missing")
					} else {
						id := fields[len(fields)-1]
						for _, args := range [][]string{{"windowfocus", "--sync", id}, {"key", "Tab"}, {"type", "--clearmodifiers", "focus-check"}} {
							if e := exec.Command("xdotool", args...).Run(); e != nil {
								err = fmt.Errorf("xdotool %v: %w", args, e)
								break
							}
						}
					}
				}
			}
			mygo.RunOnMain(func() {
				if err == nil && scroll.MaxY() <= 0 {
					err = fmt.Errorf("native scroll fixture has no scroll range: maxY=%f", scroll.MaxY())
				}
				if err == nil && (!gtkWindowFocused(win.NativeHandle()) || input.Peek() != "focus-check") {
					err = fmt.Errorf("keyboard focus input failed: active=%t value=%q", gtkWindowFocused(win.NativeHandle()), input.Peek())
				}
			})
			if err == nil {
				id := strings.TrimSpace(string(id))
				fields := strings.Fields(id)
				id = fields[len(fields)-1]
				if err == nil {
					if e := exec.Command("xdotool", "mousemove", "--sync", "--window", id, "260", "300").Run(); e != nil {
						err = e
					}
					if err == nil {
						if e := exec.Command("xdotool", "click", "--repeat", "12", "--delay", "75", "5").Run(); e != nil {
							err = e
						}
					}
					if err == nil {
						if e := exec.Command("xdotool", "click", "--repeat", "12", "--delay", "75", "5").Run(); e != nil {
							err = e
						}
					}
					time.Sleep(350 * time.Millisecond)
				}
			}
			mygo.RunOnMain(func() {
				if err == nil && scroll.Y() <= 0 {
					err = fmt.Errorf("mouse wheel did not move native scroll position: y=%f maxY=%f", scroll.Y(), scroll.MaxY())
				}
				if err == nil {
					gtkWindowResize(win.NativeHandle(), 760, 560)
				}
			})
			if err == nil {
				time.Sleep(150 * time.Millisecond)
			}
			mygo.RunOnMain(func() {
				if err == nil {
					image, e := captureGtkWindow(win.NativeHandle())
					if e != nil {
						err = e
					} else if image.Bounds().Dx() < 700 || image.Bounds().Dy() < 500 {
						err = fmt.Errorf("resized window allocation missing: %v", image.Bounds())
					}
				}
				done <- err
				win.Close()
				mygo.App.Quit()
			})
		}()
	})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
