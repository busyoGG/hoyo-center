package updater

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Engine owns confirmed in-memory update plans. Install and repair plans and
// completion receipts are persisted in Config.Work and survive a new Engine.
// Catalog endpoints and Client may be replaced before Run (e.g. local tests).
type Engine struct {
	Config   Config
	Catalog  Catalog
	writer   sync.Mutex
	mu       sync.Mutex
	prepared map[string]Content
}

func New(root string) (*Engine, error) {
	c, err := loadConfig(root)
	if err != nil {
		return nil, err
	}
	return &Engine{Config: c, Catalog: newCatalog(c), prepared: map[string]Content{}}, nil
}
func (e *Engine) List() ([]Game, error) { return e.Config.Games() }
func (e *Engine) Writing() bool {
	if e.writer.TryLock() {
		e.writer.Unlock()
		return false
	}
	return true
}
func writes(op string) bool {
	switch op {
	case "apply", "predownload", "install-apply", "install-retry", "repair-apply":
		return true
	}
	return false
}

// Run emits progress and terminal events synchronously; errors are returned and
// never emitted as successful receipts. Cancellation uses ctx and retains data.
func (e *Engine) Run(ctx context.Context, cmd Command, sink func(Event)) error {
	if sink == nil {
		sink = func(Event) {}
	}
	var sinkMu sync.Mutex
	send := func(v Event) { sinkMu.Lock(); defer sinkMu.Unlock(); sink(v) }
	if err := ctx.Err(); err != nil {
		return err
	}
	if cmd.Operation != "list" {
		if _, err := info(cmd.Code); err != nil {
			return err
		}
	}
	if blocksLaunch(cmd.Operation) {
		unlock, err := reserveGame(cmd.Code)
		if err != nil {
			return err
		}
		defer unlock()
	}
	locked := writes(cmd.Operation) || cmd.Operation == "repair-check" || cmd.Operation == "set-path"
	if locked {
		if !e.writer.TryLock() {
			return fmt.Errorf("已有任务在执行，请等待当前任务结束")
		}
		defer e.writer.Unlock()
	}
	if cmd.Operation != "list" {
		if _, err := info(cmd.Code); err != nil {
			return err
		}
		if _, err := e.Config.Entry(cmd.Code); err != nil {
			return err
		}
	}
	events, err := e.execute(ctx, cmd, send)
	if err != nil {
		return err
	}
	if writes(cmd.Operation) || cmd.Operation == "repair-check" {
		for i := len(events) - 1; i >= 0; i-- {
			if events[i].Kind != "progress" {
				if err = atomicJSON(filepath.Join(e.Config.Work, "task-results", cmd.Code+".json"), events[i]); err != nil {
					return err
				}
				break
			}
		}
	}
	for _, v := range events {
		send(v)
	}
	return nil
}
func (e *Engine) resolve(ctx context.Context, code string, pre bool) (Content, error) {
	if pre {
		_, b, err := e.Catalog.branches(ctx, code)
		if err != nil {
			return Content{}, err
		}
		if str(obj(b["pre_download"])["tag"]) != "" {
			return e.Catalog.Content(ctx, code, "", true)
		}
		if dir, err := e.Config.Directory(code); err == nil {
			if _, err = installedVersion(dir); err == nil {
				return Content{}, fmt.Errorf("官方尚未开放下一版本预下载")
			}
		}
	}
	return e.Catalog.Content(ctx, code, "", false)
}
func cloneContent(c Content) Content {
	out := c
	out.Assets = make([]Asset, len(c.Assets))
	copy(out.Assets, c.Assets)
	for i := range out.Assets {
		out.Assets[i].Chunks = append([]Chunk{}, c.Assets[i].Chunks...)
	}
	return out
}
func (e *Engine) takePrepared(code string, pre bool) (Content, error) {
	key := fmt.Sprintf("%s:%t", code, pre)
	e.mu.Lock()
	defer e.mu.Unlock()
	c, ok := e.prepared[key]
	if !ok {
		if pre {
			return c, fmt.Errorf("请先检查并确认预下载计划")
		}
		return c, fmt.Errorf("请先检查并确认更新计划")
	}
	delete(e.prepared, key)
	return c, nil
}
func (e *Engine) execute(ctx context.Context, cmd Command, sink func(Event)) ([]Event, error) {
	code := cmd.Code
	switch cmd.Operation {
	case "list":
		games, err := e.List()
		if err != nil {
			return nil, err
		}
		out := []Event{{Kind: "games", Games: games}}
		for _, g := range games {
			p := filepath.Join(e.Config.Work, "task-results", g.Code+".json")
			if exists(p) {
				var event Event
				if err = readJSON(p, &event); err != nil {
					return nil, err
				}
				event.Kind = "completion"
				event.Code = g.Code
				out = append(out, event)
			}
		}
		return out, nil
	case "availability":
		return e.availability(ctx, code, sink)
	case "check", "precheck":
		pre := cmd.Operation == "precheck"
		c, err := e.resolve(ctx, code, pre)
		if err != nil {
			return nil, err
		}
		if dir, err := e.Config.Directory(code); err == nil {
			filterInstalled(&c, dir)
			if err = e.withPrevious(ctx, &c); err != nil {
				return nil, err
			}
			if pre {
				if err = removeReusable(&c, dir); err != nil {
					return nil, err
				}
			}
		}
		e.mu.Lock()
		e.prepared[fmt.Sprintf("%s:%t", code, pre)] = cloneContent(c)
		e.mu.Unlock()
		cache, err := newCache(ctx, e.Config, e.Catalog, c, sink)
		if err != nil {
			return nil, err
		}
		missing := uint64(0)
		for _, ch := range chunks(c) {
			if b, err := cache.local(ch); err != nil {
				return nil, err
			} else if b == nil {
				missing += chunkAmount(ch)
			}
		}
		return []Event{result(fmt.Sprintf("版本 %s · 预计补下载 %.2f GiB · 优先复用本地与缓存资源", c.Version, float64(missing)/1073741824))}, nil
	case "predownload":
		c, err := e.takePrepared(code, true)
		if err != nil {
			return nil, err
		}
		if dir, err := e.Config.Directory(code); err == nil {
			filterInstalled(&c, dir)
			if err = removeReusable(&c, dir); err != nil {
				return nil, err
			}
		}
		cache, err := newCache(ctx, e.Config, e.Catalog, c, sink)
		if err != nil {
			return nil, err
		}
		all := chunks(c)
		if err = e.fetchAll(cache, all); err != nil {
			return nil, err
		}
		from, _ := e.Config.Version(code)
		if err = cache.pack(all, code, c.Version, e.Config.SophonRegion, from); err != nil {
			return nil, err
		}
		return []Event{result("预下载完成 · 资源已缓存，尚未安装")}, nil
	case "apply":
		dir, err := e.Config.Directory(code)
		if err != nil {
			return nil, err
		}
		current, err := e.Config.Version(code)
		if err != nil {
			return nil, err
		}
		c, err := e.takePrepared(code, false)
		if err != nil {
			return nil, err
		}
		if compareVersions(current, c.Version) > 0 {
			return nil, fmt.Errorf("本地版本高于所选目标，未执行降级")
		}
		if current == c.Version {
			return []Event{result("已是最新版本，无需更新")}, nil
		}
		filterInstalled(&c, dir)
		if err = e.deploy(ctx, c, dir, sink, false, ""); err != nil {
			return nil, err
		}
		if err = e.Config.WriteVersion(code, c.Version); err != nil {
			return nil, err
		}
		return []Event{result("更新完成 · 可以启动游戏")}, nil
	case "set-path":
		if cmd.Path == "" {
			return nil, fmt.Errorf("请选择安装位置")
		}
		p, err := filepath.Abs(cmd.Path)
		if err != nil {
			return nil, err
		}
		p, err = filepath.EvalSymlinks(p)
		if err != nil {
			return nil, err
		}
		in, _ := info(code)
		child := filepath.Join(p, in[2])
		found := ""
		for _, candidate := range []string{p, child} {
			if m, err := os.Stat(filepath.Join(candidate, in[3])); err == nil && m.Mode().IsRegular() {
				found = candidate
				break
			}
		}
		if found != "" {
			if _, err = installedVersion(found); err != nil {
				return nil, err
			}
			if err = e.Config.Register(code, found); err != nil {
				return nil, err
			}
			games, err := e.List()
			return []Event{{Kind: "configured", Games: games, UserMessage: "已识别并保存游戏安装位置"}}, err
		}
		return []Event{{Kind: "install_target", Code: code, Target: child}}, nil
	case "install-preview":
		v, err := e.preview(ctx, code, cmd.Path)
		return []Event{v}, err
	case "install-status":
		record, err := e.latest(code)
		if err != nil {
			return nil, err
		}
		if record == nil {
			return []Event{{Kind: "install_state", Code: code, UserMessage: "没有待恢复的安装任务"}}, nil
		}
		return []Event{installEvent(record, "install_state")}, nil
	case "install-apply", "install-retry":
		v, err := e.install(ctx, cmd, sink)
		return []Event{v}, err
	case "repair-check":
		return e.repairCheck(ctx, code, sink)
	case "repair-apply":
		var v map[string]any
		if err := readJSON(filepath.Join(e.Config.Work, "repair-plans", code+".json"), &v); err != nil {
			return nil, fmt.Errorf("请先检查游戏文件: %w", err)
		}
		dir, err := e.Config.Directory(code)
		if err != nil {
			return nil, err
		}
		id, err := identity(dir)
		if err != nil {
			return nil, err
		}
		version, err := e.Config.Version(code)
		if err != nil {
			return nil, err
		}
		if !same(v["directory_identity"], id) || str(v["version"]) != version {
			return nil, fmt.Errorf("游戏版本或安装位置已改变，请重新检查文件")
		}
		c, err := contentValue(v["content"])
		if err != nil {
			return nil, err
		}
		if err = e.deploy(ctx, c, dir, sink, true, ""); err != nil {
			return nil, err
		}
		return []Event{result("游戏修复完成 · 文件校验通过，可以启动游戏")}, nil
	default:
		return nil, fmt.Errorf("未知操作: %s", cmd.Operation)
	}
}
func (e *Engine) repairCheck(ctx context.Context, code string, sink func(Event)) ([]Event, error) {
	dir, err := e.Config.Directory(code)
	if err != nil {
		return nil, err
	}
	version, err := e.Config.Version(code)
	if err != nil {
		return nil, err
	}
	c, err := e.Catalog.Content(ctx, code, version, false)
	if err != nil {
		return nil, err
	}
	filterInstalled(&c, dir)
	root, err := openDirectory(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	total, done := uint64(0), uint64(0)
	for _, a := range c.Assets {
		total += a.Size
	}
	broken := []string{}
	damaged := c
	damaged.Assets = nil
	for _, a := range c.Assets {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if !a.Directory && !valid(root, a) {
			broken = append(broken, a.Name)
			damaged.Assets = append(damaged.Assets, a)
		}
		done += a.Size
		sink(Event{Kind: "progress", Phase: "verify", Completed: done, Total: total, Unit: "bytes"})
	}
	cache, err := newCache(ctx, e.Config, e.Catalog, damaged, sink)
	if err != nil {
		return nil, err
	}
	missing := uint64(0)
	for _, ch := range chunks(damaged) {
		b, err := cache.local(ch)
		if err != nil {
			return nil, err
		}
		if b == nil {
			missing += chunkAmount(ch)
		}
	}
	id, err := identity(dir)
	if err != nil {
		return nil, err
	}
	record := map[string]any{"code": code, "version": version, "directory": dir, "directory_identity": id, "content": c, "broken": broken}
	if err = atomicJSON(filepath.Join(e.Config.Work, "repair-plans", code+".json"), record); err != nil {
		return nil, err
	}
	msg := "文件完整，无需修复"
	if len(broken) > 0 {
		msg = fmt.Sprintf("发现 %d 个缺失或损坏文件，预计补下载 %.1f MiB；确认后修复，不升级游戏", len(broken), float64(missing)/1048576)
	}
	v := result(msg)
	v.RepairNeeded = boolean(len(broken) > 0)
	return []Event{v}, nil
}
