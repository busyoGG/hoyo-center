package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo/ui"
)

func TestShaderEnableConfirmationDoesNotInstall(t *testing.T) {
	a, s := launchFixture(t)
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", root)
	m, err := launch.NewWithPaths(a.Root, launch.Paths{Profiles: filepath.Join(root, "profiles.json"), State: filepath.Join(root, "state"), Executable: "/not-run"})
	if err != nil {
		t.Fatal(err)
	}
	s.manager = m
	profile := launch.ScriptProfile("hk4e")
	c := launch.NewCompatibility()
	c.Runner = launch.Proton
	c.Tool = "/not-run"
	profile.Method = launch.Method{Kind: "compatibility", Compatibility: c}
	if err = m.SaveProfile(profile); err != nil {
		t.Fatal(err)
	}
	p := a.shaderState("hk4e")
	p.result = shader.Result{State: "ready", Directory: "/not-read"}
	p.archive = "/not-read"
	p.probe = "/not-run"
	a.shaderGame = "hk4e"
	tt := ui.NewTester(func(c *ui.Context) { a.renderShader(c, "hk4e") }, 1400, 1100)
	if err = tt.Click("启用到当前方案…"); err != nil {
		t.Fatal(err)
	}
	if !p.confirmEnable || p.busy || !tt.HasText("确认启用") {
		t.Fatal("first click performed work or missing confirmation")
	}
	if _, err = os.Stat(shader.ActivationRoot()); !os.IsNotExist(err) {
		t.Fatal("created activation before consent")
	}
	if err = tt.Click("暂不启用"); err != nil {
		t.Fatal(err)
	}
	if p.confirmEnable || p.busy {
		t.Fatal("cancel changed activation")
	}
	a.enableShader("hk4e")
	profile.Name = "changed after first click"
	if err = m.SaveProfile(profile); err != nil {
		t.Fatal(err)
	}
	a.enableShader("hk4e")
	if p.confirmEnable || p.busy || p.message != "默认方案已变化，请重新确认" {
		t.Fatal("accepted changed confirmation", p.message)
	}
}

func TestShaderWritableRootPreservesEffectiveSettings(t *testing.T) {
	for _, tc := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"MESA_SHADER_CACHE_DIR": "/manual", "XDG_CACHE_HOME": "/other"}, "/manual"},
		{map[string]string{"XDG_CACHE_HOME": "/xdg"}, "/xdg"},
		{map[string]string{"HOME": "/home/fixture"}, "/home/fixture/.cache"},
	} {
		got, err := shaderWritableRoot(tc.env)
		if err != nil || got != tc.want {
			t.Fatal(got, err)
		}
	}
	if _, err := shaderWritableRoot(map[string]string{"MESA_SHADER_CACHE_DIR": "relative"}); err == nil {
		t.Fatal("accepted relative manual root")
	}
}
