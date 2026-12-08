package desktop

import (
	"context"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo/ui"
)

func TestShaderPageProgressCancellationScope(t *testing.T) {
	a := fixtureApp(t)
	a.shaderGame = "bh3"
	p := a.shaderState("bh3")
	p.advanced = true
	task, cancel := context.WithCancel(context.Background())
	defer cancel()
	other, stopOther := context.WithCancel(context.Background())
	defer stopOther()
	calls := 0
	p.busy = true
	p.cancel = func() { calls++; cancel() }
	p.progress = shader.Progress{Phase: "验证缓存命中（第1轮 · 269批需补编译）", Done: 8896, Total: 13468}
	tt := ui.NewTester(func(c *ui.Context) { a.renderShader(c, "bh3") }, 1100, 1000)
	if !tt.HasText("验证缓存命中（第1轮 · 269批需补编译） · 8896 / 13468") {
		t.Fatal("progress must preserve misses rather than imply success")
	}
	if tt.HasText("启用到当前方案…") {
		t.Fatal("unfinished task offers activation")
	}
	if e := tt.Click("构建并验证"); e != nil {
		t.Fatal(e)
	}
	if !p.busy || task.Err() != nil {
		t.Fatal("disabled start changed active task")
	}
	if e := tt.Click("取消任务"); e != nil {
		t.Fatal(e)
	}
	if calls != 1 || task.Err() != context.Canceled || other.Err() != nil {
		t.Fatal("cancel must reach only this page task")
	}
	if !p.busy || p.result.State == "ready" {
		t.Fatal("cancel request must await task completion and not publish")
	}
	// Simulate worker completion; no Wine, driver or task runner is invoked.
	p.busy = false
	p.cancel = nil
	p.message = "任务已取消 · 未发布可用缓存"
	tt.Frame()
	if tt.HasText("取消任务") || !tt.HasText(p.message) || tt.HasText("启用到当前方案…") {
		t.Fatal("canceled result must not remain running or activatable")
	}
}
