package updater

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (e *Engine) availability(ctx context.Context, code string, sink func(Event)) ([]Event, error) {
	_, b, err := e.Catalog.branches(ctx, code)
	if err != nil {
		return nil, err
	}
	current, _ := e.Config.Version(code)
	version, ok := obj(b["main"])["tag"].(string)
	if !ok {
		return nil, fmt.Errorf("正式版本不可用")
	}
	pre := str(obj(b["pre_download"])["tag"])
	target := pre
	if target == "" && current == "" {
		target = version
	}
	release := Availability{Available: current != "" && compareVersions(current, version) < 0, Version: version, Title: "发现新版本", Reason: "正式版更新优先复用本地文件和预下载缓存"}
	if current == "" {
		release.Title = "未安装"
		release.Reason = "可先下载资源，再选择位置安装"
	} else if compareVersions(current, version) >= 0 {
		release.Title = "已下载 · 已是最新"
	}
	pred := Availability{Available: target != "", Version: target, Title: "可预下载", Reason: "官方尚未开放下一版本预下载", CacheComplete: boolean(false)}
	if target == "" {
		pred.Title = "尚未开放"
	} else if current == "" {
		pred.Title = "可整包预下载"
	}
	if pre != "" {
		pred.Reason = "来源：官方预下载版"
	} else if target != "" {
		pred.Reason = "来源：当前正式版整包"
	}
	if target != "" {
		c, err := newCache(ctx, e.Config, e.Catalog, Content{Code: code, Version: target}, sink)
		if err != nil {
			return nil, err
		}
		if c.fastCompleteFor(code, target, e.Config.SophonRegion, current) {
			pred.Title = "已下载"
			pred.Available = false
			pred.CacheComplete = boolean(true)
		}
	}
	if release.Available {
		c, err := newCache(ctx, e.Config, e.Catalog, Content{Code: code, Version: version}, sink)
		if err != nil {
			return nil, err
		}
		release.CacheComplete = boolean(c.fastCompleteFor(code, version, e.Config.SophonRegion, current))
	}
	event := Event{Kind: "availability", Release: &release, Predownload: &pred, CachePending: boolean(false)}
	// Values must not share mutable card pointers with a callback retaining events.
	copyEvent := func() Event { v := event; r, p := release, pred; v.Release = &r; v.Predownload = &p; return v }
	sink(copyEvent())
	if !e.writer.TryLock() {
		return []Event{copyEvent()}, nil
	}
	defer e.writer.Unlock()
	for _, isPre := range []bool{false, true} {
		card := &release
		if isPre {
			card = &pred
		}
		if !card.Available || (card.CacheComplete != nil && *card.CacheComplete) {
			continue
		}
		scope, err := e.Config.Scope(code, card.Version)
		if err != nil {
			return nil, err
		}
		hasCache := exists(scope)
		if !hasCache {
			entries, _ := os.ReadDir(e.Config.Spool)
			for _, entry := range entries {
				if strings.HasSuffix(entry.Name(), ".chunk") {
					hasCache = true
					break
				}
			}
		}
		if !hasCache {
			continue
		}
		c, err := e.Catalog.Content(ctx, code, card.Version, isPre && pre != "")
		if err != nil {
			return nil, err
		}
		if dir, err := e.Config.Directory(code); err == nil {
			filterInstalled(&c, dir)
			if err = e.withPrevious(ctx, &c); err != nil {
				return nil, err
			}
			if err = removeReusable(&c, dir); err != nil {
				return nil, err
			}
		}
		cache, err := newCache(ctx, e.Config, e.Catalog, c, sink)
		if err != nil {
			return nil, err
		}
		all := chunks(c)
		complete := true
		for _, ch := range all {
			b, err := cache.local(ch)
			if err != nil || b == nil {
				complete = false
				break
			}
		}
		if complete {
			if err = cache.pack(all, code, card.Version, e.Config.SophonRegion, current); err != nil {
				return nil, err
			}
			card.CacheComplete = boolean(true)
			if isPre {
				card.Available = false
				card.Title = "已下载"
				card.Reason += " · 资源已缓存，尚未安装"
			} else {
				card.Title = "资源已下载 · 待安装"
			}
		}
	}
	sink(copyEvent())
	return []Event{copyEvent()}, nil
}
func (e *Engine) jobs() string { return filepath.Join(e.Config.Work, "install-jobs") }
