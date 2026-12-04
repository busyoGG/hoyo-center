package desktop

import (
	"embed"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets
var artwork embed.FS

func assetBytes(path string) []byte { b, _ := artwork.ReadFile("assets/" + path); return b }

var pictures sync.Map

func picture(path string) *ui.Bitmap {
	if v, ok := pictures.Load(path); ok {
		return v.(*ui.Bitmap)
	}
	b, err := ui.DecodeBitmap(assetBytes(path))
	if err != nil {
		return nil
	}
	v, _ := pictures.LoadOrStore(path, b)
	return v.(*ui.Bitmap)
}

type appearance struct{ Mode, Path string }

func loadAppearance() appearance {
	base, _ := os.UserConfigDir()
	path := filepath.Join(base, "hoyo-center", "appearance")
	b, _ := os.ReadFile(path)
	mode := strings.TrimSpace(string(b))
	if mode != "dark" && mode != "light" {
		mode = "auto"
	}
	return appearance{mode, path}
}
func (a *App) setAppearance(mode string) {
	a.theme.Mode = mode
	path := a.theme.Path
	go func() {
		err := os.MkdirAll(filepath.Dir(path), 0700)
		if err == nil {
			err = os.WriteFile(path, []byte(mode), 0600)
		}
		if err != nil {
			a.Update(func() { a.page(a.SelectedCode).Status = "无法保存外观设置，请检查配置目录权限。" })
		}
	}()
}
func swatch(dark bool, n uint32) ui.Color {
	if !dark {
		switch n {
		case 0x0c1220:
			n = 0xf5f7fb
		case 0x1c2a40:
			n = 0xe8eef7
		case 0x30405a:
			n = 0xdde5ef
		case 0x111b2b:
			n = 0xc9d6e8
		case 0x162234:
			n = 0xffffff
		case 0x22374a:
			n = 0xa6ded0
		case 0x172e34:
			n = 0xe3f4ee
		case 0x231e37, 0x343045:
			n = 0xeee8fa
		case 0x173b34:
			n = 0xd9f2e7
		case 0x263243:
			n = 0xe1e7ef
		case 0x29364b:
			n = 0xdce3ec
		case 0xe5edf7:
			n = 0x1d2939
		case 0xc0cad9:
			n = 0x394a60
		case 0x92a6bb, 0x9aabba:
			n = 0x53657b
		case 0x8996a8:
			n = 0x617186
		case 0x79e2cf:
			n = 0x086d5b
		case 0xb6a0ff:
			n = 0x6943b4
		case 0x2b615d:
			n = 0x9bcabd
		case 0x514276:
			n = 0xc3b1e3
		}
	}
	return ui.RGB(uint8(n>>16), uint8(n>>8), uint8(n))
}

// SuperellipsePath returns a true fourth-power corner outline, not a
// platform-dependent Radius. extent is the corner's square extent in DIPs.
func SuperellipsePath(r ui.Rect, extent float32) *ui.Path {
	extent = min(extent, r.W/2, r.H/2)
	p := &ui.Path{}
	centers := [][2]float32{{r.X + r.W - extent, r.Y + extent}, {r.X + r.W - extent, r.Y + r.H - extent}, {r.X + extent, r.Y + r.H - extent}, {r.X + extent, r.Y + extent}}
	for corner, c := range centers {
		for i := 0; i <= 48; i++ {
			theta := -math.Pi/2 + float64(corner)*math.Pi/2 + float64(i)*math.Pi/96
			co, si := math.Cos(theta), math.Sin(theta)
			x := c[0] + extent*float32(math.Copysign(math.Sqrt(math.Abs(co)), co))
			y := c[1] + extent*float32(math.Copysign(math.Sqrt(math.Abs(si)), si))
			if corner == 0 && i == 0 {
				p.MoveTo(x, y)
			} else {
				p.LineTo(x, y)
			}
		}
	}
	return p.Close()
}
func cornerMasks(p *ui.Painter, r ui.Rect, extent float32, color ui.Color, all bool) {
	extent = min(extent, r.W/2, r.H/2)
	for _, corner := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		right, bottom := corner[0], corner[1]
		if bottom && !all {
			continue
		}
		point := func(x, y float32) (float32, float32) {
			if right {
				x = r.W - x
			}
			if bottom {
				y = r.H - y
			}
			return r.X + x, r.Y + y
		}
		path := &ui.Path{}
		x, y := point(0, 0)
		path.MoveTo(x, y)
		for i := 0; i <= 96; i++ {
			angle := float64(i) * math.Pi / 192
			x = extent * (1 - float32(math.Sqrt(math.Sin(angle))))
			y = extent * (1 - float32(math.Sqrt(math.Cos(angle))))
			x, y = point(x, y)
			path.LineTo(x, y)
		}
		path.Close()
		p.FillPath(path, color)
	}
}
func themeGlyph(c *ui.Context, light bool, color ui.Color) {
	ui.Box(c).Size(24, 24).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+12, r.Y+12
		if light {
			p.StrokePath((&ui.Path{}).Circle(x, y, 4.5), 1.7, color)
			for i := 0; i < 8; i++ {
				theta := float64(i) * math.Pi / 4
				co, si := float32(math.Cos(theta)), float32(math.Sin(theta))
				p.Line(x+7.5*co, y+7.5*si, x+10*co, y+10*si, 1.7, color)
			}
		} else {
			moon := (&ui.Path{}).MoveTo(x+3, y-9).CubeTo(x-11, y-8, x-11, y+10, x+2, y+9).CubeTo(x+6, y+9, x+9, y+5, x+9, y+2).CubeTo(x, y+6, x-3, y-3, x+3, y-9).Close()
			p.FillPath(moon, color)
		}
	})
}
func (a *App) colors(c *ui.Context) (bool, func(uint32) ui.Color) {
	dark := a.systemDark
	if !a.running && a.theme.Mode == "auto" {
		dark = c.Theme().Dark
	}
	if a.theme.Mode == "dark" {
		dark = true
	}
	if a.theme.Mode == "light" {
		dark = false
	}
	color := func(n uint32) ui.Color { return swatch(dark, n) }
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	t = t.WithPreferences(c.Preferences())
	t = t.WithAccent(color(0x79e2cf))
	t.Background = color(0x1c2a40)
	t.Text = color(0xe5edf7)
	t.TextMuted = color(0x92a6bb)
	t.Surface = color(0x162234)
	t.Font = desktopFont
	t.FontSize = 14
	t.Radius = 14
	c.SetTheme(t)
	return dark, color
}
func officialDirectory(code string) string {
	switch code {
	case "hyg":
		return "PetitPlanet Game"
	case "hk4e":
		return "Genshin Impact Game"
	case "hkrpg":
		return "Star Rail Game"
	case "nap":
		return "ZenlessZoneZero Game"
	case "bh3":
		return "Honkai Impact 3rd Game"
	}
	return "游戏目录"
}
func installStateLabel(state string) string {
	switch state {
	case "planned":
		return "预览已就绪"
	case "downloading":
		return "正在下载"
	case "verifying":
		return "正在校验"
	case "verified":
		return "校验完成，等待发布"
	case "publishing":
		return "正在发布文件"
	case "published_unregistered":
		return "文件已发布，尚未登记（不是安装成功）"
	case "registered":
		return "安装已登记"
	case "":
		return "无待恢复安装"
	default:
		return "等待检查恢复状态"
	}
}
func versionLabel(version string) string {
	if version == "" {
		return "未安装"
	}
	return version
}
func nonempty(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
func categoryTitle(pre bool) string {
	if pre {
		return "版本预下载"
	}
	return "游戏更新"
}
