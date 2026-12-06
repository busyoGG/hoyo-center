package desktop

import (
	"reflect"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo/ui"
)

func TestLaunchGraphicsDefaultExpanded(t *testing.T) {
	a, _ := launchFixture(t)
	e := &launchEditor{app: a, game: "nap"}
	p := launch.ScriptProfile("nap")
	p.Method = launch.Method{Kind: "compatibility", Compatibility: launch.NewCompatibility()}
	p.Method.Arguments = []string{"-use-d3d12", "argument with spaces"}
	e.load(p)
	if !e.advanced {
		t.Fatal("graphics settings must default to expanded")
	}
	tt := ui.NewTester(func(c *ui.Context) { e.view(c) }, 850, 2200)
	if !tt.HasText("使用 DX12 启动") || !tt.HasText("DLL 覆盖") {
		t.Fatal(tt.Texts())
	}
	got, err := e.draft()
	if err != nil || !reflect.DeepEqual(got.Method.Arguments, p.Method.Arguments) {
		t.Fatalf("opening editor changed arguments: %v %v", got.Method.Arguments, err)
	}
	if err := tt.Click("使用 DX12 启动"); err != nil {
		t.Fatal(err)
	}
	got, err = e.draft()
	if err != nil || !reflect.DeepEqual(got.Method.Arguments, []string{"argument with spaces", "-force-d3d11"}) {
		t.Fatalf("switch did not select DX11: %v %v", got.Method.Arguments, err)
	}
	if err := tt.Click("使用 DX12 启动"); err != nil {
		t.Fatal(err)
	}
	got, err = e.draft()
	if err != nil || !reflect.DeepEqual(got.Method.Arguments, []string{"argument with spaces", "-use-d3d12"}) {
		t.Fatalf("switch did not select DX12: %v %v", got.Method.Arguments, err)
	}
	e.game = "hk4e"
	tt.Frame()
	if !tt.HasText("使用 DX12 启动") {
		t.Fatal("API control missing for other games")
	}
}

func TestLaunchDX12SwitchArguments(t *testing.T) {
	e := &launchEditor{game: "nap"}
	p := launch.ScriptProfile("nap")
	p.Method = launch.Method{Kind: "compatibility", Compatibility: launch.NewCompatibility()}
	p.Method.Arguments = []string{"-logFile", "a b.log", "-use-d3d12", "-force-d3d11", "-force-d3d12", "-use-d3d12"}
	e.load(p)
	for _, enabled := range []bool{false, true, true, false} {
		if err := e.setDX12(enabled); err != nil {
			t.Fatal(err)
		}
		got, err := e.draft()
		api := "-force-d3d11"
		if enabled {
			api = "-use-d3d12"
		}
		want := []string{"-logFile", "a b.log", api}
		if err != nil || !reflect.DeepEqual(got.Method.Arguments, want) {
			t.Fatalf("enabled=%v: got %q, err=%v", enabled, got.Method.Arguments, err)
		}
	}
	e.set("args", "'unterminated")
	if err := e.setDX12(true); err == nil || e.value("args") != "'unterminated" {
		t.Fatal("invalid arguments were overwritten")
	}
}
