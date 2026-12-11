package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/launch"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestDiagnosticPreview(t *testing.T) {
	for _, mode := range []string{"dark", "light"} {
		for _, width := range []int{720, 1200} {
			a := fixtureApp(t)
			a.SelectedCode = "nap"
			a.theme.Mode = mode
			a.diagnostic = &diagnosticUI{game: "nap", stage: "pre", loaded: true, log: "演示日志：前置脚本已退出。", report: &launch.Diagnostic{Session: launch.Session{Game: "nap", ProfileName: "演示方案", State: launch.Failed}, Runner: "proton", Tool: "/demo/compatibility-tool", Prefix: "/demo/prefix", Wine: "/demo/tool/files/bin/wine", Executable: "/demo/game.exe", RequestedAPI: "DX11（启动参数，非运行证据）", LibraryStatus: "已配置只读库挂载；实际命中未知", Stages: []launch.DiagnosticStage{{Key: "prepare", Name: "准备", Status: "成功"}, {Key: "pre", Name: "前置脚本", Status: "失败", Advice: "前置脚本返回非零退出码，请检查脚本；未自动重跑"}, {Key: "dpi", Name: "DPI 设置", Status: "未知"}, {Key: "game", Name: "游戏进程", Status: "未知"}, {Key: "post", Name: "退出脚本", Status: "跳过"}}}}
			tt := ui.NewTester(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.Text("演示数据 · 非真实启动结果"); a.renderDiagnostic("nap") })
			}, float32(width), 1100)
			if dir := os.Getenv("HOYO_DIAGNOSTIC_PREVIEW"); dir != "" {
				_ = os.MkdirAll(dir, 0700)
				name := mode + "-wide.png"
				if width == 720 {
					name = mode + "-narrow.png"
				}
				f, err := os.Create(filepath.Join(dir, name))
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
	}
}
