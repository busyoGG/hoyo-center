package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func contentValue(v any) (Content, error) {
	var c Content
	b, err := canonicalJSON(v)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(b, &c)
	return c, err
}
func installEvent(record map[string]any, kind string) Event {
	p, j := obj(record["plan"]), obj(record["journal"])
	state := str(j["state"])
	if state == "" {
		state = "planned"
	}
	retry := "none"
	switch state {
	case "planned", "downloading":
		retry = "download"
	case "verifying":
		retry = "verify"
	case "verified", "publishing":
		retry = "publish"
	case "published_unregistered":
		retry = "register"
	}
	msg := "发现未完成安装，可继续原任务"
	if state == "registered" {
		msg = "安装完成 · 可以启动游戏"
	} else if state == "planned" {
		msg = "请确认安装内容和磁盘空间"
	}
	return Event{Kind: kind, Code: str(p["code"]), PlanID: str(p["plan_id"]), PlanDigest: str(p["plan_digest"]), Version: str(p["version"]), Target: str(obj(p["target"])["absolute"]), Categories: p["categories"], SpaceByFS: p["space_by_fs"], State: state, RetryAction: retry, OK: boolean(state == "registered"), UserMessage: msg}
}
func (e *Engine) latest(code string) (map[string]any, error) {
	entries, err := os.ReadDir(e.jobs())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var latest map[string]any
	var stamp time.Time
	for _, entry := range entries {
		name := entry.Name()
		if filepath.Ext(name) != ".json" || !isUUID(name[:len(name)-5]) {
			continue
		}
		var record map[string]any
		if err = readJSON(filepath.Join(e.jobs(), name), &record); err != nil {
			return nil, err
		}
		if str(obj(record["plan"])["code"]) != code {
			continue
		}
		m, err := entry.Info()
		if err != nil {
			return nil, err
		}
		if latest == nil || !m.ModTime().Before(stamp) {
			latest = record
			stamp = m.ModTime()
		}
	}
	return latest, nil
}
func (e *Engine) preview(ctx context.Context, code, target string) (Event, error) {
	fail := func(s string) (Event, error) { return Event{}, fmt.Errorf("%s", s) }
	if e.Config.Region != "cn" || (code != "hk4e" && code != "hyg") {
		return fail("暂不支持此游戏的首次安装；可接入已有安装或预下载资源")
	}
	if target == "" {
		return fail("请选择安装位置")
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return Event{}, err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return Event{}, err
	}
	target = filepath.Join(parent, filepath.Base(abs))
	var initial any
	if exists(target) {
		initial, err = identity(target)
		if err != nil {
			return Event{}, err
		}
		if !emptyDir(target) {
			return fail("目标目录非空，请选择其他位置或恢复原安装任务")
		}
	}
	content, err := e.Catalog.Content(ctx, code, "", false)
	if err != nil {
		return Event{}, err
	}
	required := []string{"PetitPlanet.exe", "GameAssembly.dll", "UnityPlayer.dll", "PetitPlanet_Data/globalgamemanagers", "PetitPlanet_Data/boot.config"}
	version, build := "1.0.0", "MGbZdCUERe2N"
	if code == "hk4e" {
		required = []string{"YuanShen.exe", "YuanShen_Data/globalgamemanagers", "YuanShen_Data/boot.config", "pkg_version"}
		version, build = "7.2.0", "asDgc67wRUeO"
	}
	good := content.Version == version && content.BuildID == build
	categories, names := map[string]bool{}, map[string]bool{}
	for _, c := range content.Categories {
		categories[c] = true
	}
	for _, a := range content.Assets {
		names[a.Name] = true
	}
	for _, c := range []string{"game", "zh-cn", "en-us", "ja-jp", "ko-kr"} {
		good = good && categories[c]
	}
	for _, n := range required {
		good = good && names[n]
	}
	if !good {
		return fail("当前版本完整安装依据不匹配，未生成安装计划")
	}
	installed, maxAsset := uint64(0), uint64(0)
	for _, a := range content.Assets {
		installed += a.Size
		if a.Size > maxAsset {
			maxAsset = a.Size
		}
	}
	network := amount(chunks(content))
	peak := installed + network + maxAsset + 128*1024*1024
	available, err := freeSpace(parent)
	if err != nil {
		return Event{}, err
	}
	if peak > available {
		return fail(fmt.Sprintf("目标磁盘空间不足：需要 %.1f GiB，可用 %.1f GiB", float64(peak)/1073741824, float64(available)/1073741824))
	}
	snapshot, err := e.Config.Entry(code)
	if err != nil {
		return Event{}, err
	}
	pid, err := identity(parent)
	if err != nil {
		return Event{}, err
	}
	id := uuid()
	plan := map[string]any{"registration_snapshot": snapshot, "schema_version": 2, "plan_id": id, "code": code, "region": e.Config.Region, "version": content.Version, "categories": content.Categories, "target": map[string]any{"absolute": target, "parent": parent, "parent_identity": pid, "initial_identity": initial}, "content": content, "space_by_fs": []any{map[string]any{"network_bytes": network, "installed_bytes": installed, "cache_bytes": network, "additional_peak_bytes": peak, "available_bytes": available}}}
	digest, err := digestPlan(plan)
	if err != nil {
		return Event{}, err
	}
	plan["plan_digest"] = digest
	record := map[string]any{"plan": plan, "journal": map[string]any{"state": "planned"}}
	if err = atomicJSON(filepath.Join(e.jobs(), id+".json"), record); err != nil {
		return Event{}, err
	}
	return installEvent(record, "install_plan"), nil
}
func legacyContent(p map[string]any) (Content, error) {
	c := Content{Code: str(p["code"]), Version: str(p["version"]), Branch: "main", BuildID: str(p["build_id"]), Categories: []string{"game"}, Assets: []Asset{}, PreviousAssets: []Asset{}}
	as, ok := p["assets"].([]any)
	if !ok || c.Version == "" {
		return c, fmt.Errorf("旧计划资源无效")
	}
	for _, v := range as {
		a := obj(v)
		asset := Asset{Name: str(a["path"]), MD5: str(a["md5"]), Size: number(a["size"]), Category: "game", Chunks: []Chunk{}}
		if err := relative(asset.Name); err != nil {
			return c, err
		}
		cs, ok := a["chunks"].([]any)
		if !ok || asset.MD5 == "" {
			return c, fmt.Errorf("旧计划分片无效")
		}
		for _, v := range cs {
			ch := obj(v)
			if str(ch["url"]) == "" || str(ch["md5"]) == "" || ch["size"] == nil {
				return c, fmt.Errorf("旧计划分片无效")
			}
			asset.Chunks = append(asset.Chunks, Chunk{MD5: str(ch["md5"]), Offset: number(ch["offset"]), Size: number(ch["size"]), CompressedSize: number(ch["compressed_size"]), URL: str(ch["url"]), Compressed: str(ch["encoding"]) == "zstd"})
		}
		c.Assets = append(c.Assets, asset)
	}
	return c, nil
}
func (e *Engine) install(ctx context.Context, cmd Command, sink func(Event)) (Event, error) {
	fail := func(s string) (Event, error) { return Event{}, fmt.Errorf("%s", s) }
	id := cmd.PlanID
	if !isUUID(id) {
		return fail("请先确认安装计划")
	}
	file := filepath.Join(e.jobs(), id+".json")
	var record map[string]any
	if err := readJSON(file, &record); err != nil {
		return Event{}, err
	}
	p, j := obj(record["plan"]), obj(record["journal"])
	if record["journal"] == nil {
		record["journal"] = j
	}
	digest := str(p["plan_digest"])
	actual, err := digestPlan(p)
	if err != nil {
		return Event{}, err
	}
	if digest == "" || digest != cmd.PlanDigest || actual != digest || str(p["code"]) != cmd.Code {
		return fail("安装计划已改变，请重新预览")
	}
	t := obj(p["target"])
	target := str(t["absolute"])
	if !filepath.IsAbs(target) || target == "/" {
		return fail("目标路径无效")
	}
	parent := filepath.Dir(target)
	parentID, err := identity(parent)
	if err != nil {
		return Event{}, err
	}
	if !same(parentID, t["parent_identity"]) {
		return fail("安装位置已改变，拒绝覆盖")
	}
	var c Content
	if number(p["schema_version"]) == 2 {
		c, err = contentValue(p["content"])
	} else {
		c, err = legacyContent(p)
	}
	if err != nil {
		return Event{}, err
	}
	state := str(j["state"])
	if state == "registered" {
		return installEvent(record, "install_result"), nil
	}
	if p["registration_snapshot"] != nil {
		entry, err := e.Config.Entry(cmd.Code)
		if err != nil {
			return Event{}, err
		}
		var current any = entry
		if number(p["schema_version"]) == 1 {
			current = map[string]any{"code": entry["code"], "dir": entry["dir"], "config": entry["config"]}
		}
		snapshot := p["registration_snapshot"]
		registered := map[string]any{}
		for k, v := range obj(snapshot) {
			registered[k] = v
		}
		registered["dir"] = target
		registered["config"] = filepath.Join(target, "config.ini")
		own := false
		if same(current, registered) && exists(target) {
			tid, err := identity(target)
			if err != nil {
				return Event{}, err
			}
			own = same(j["payload_identity"], tid)
		}
		if _, ok := snapshot.(map[string]any); ok && !same(current, snapshot) && !own {
			return fail("游戏路径配置已改变，请重新预览安装计划")
		}
	}
	parentRoot, err := openDirectory(parent)
	if err != nil {
		return Event{}, err
	}
	defer parentRoot.Close()
	jobName := ".hoyo-install-" + id
	job := filepath.Join(parent, jobName)
	marker := filepath.Join(job, "identity.json")
	if !exists(job) {
		if err = parentRoot.mkdir(jobName); err != nil {
			return Event{}, err
		}
		if err = atomicJSON(marker, map[string]any{"plan_id": id, "plan_digest": digest}); err != nil {
			return Event{}, err
		}
	} else {
		jid, err := identity(job)
		if err != nil {
			return Event{}, err
		}
		if exists(marker) {
			var m map[string]any
			if err = readJSON(marker, &m); err != nil {
				return Event{}, err
			}
			if str(m["plan_digest"]) != digest {
				return fail("暂存任务不匹配")
			}
		} else if same(j["job_identity"], jid) || emptyDir(job) {
			if err = atomicJSON(marker, map[string]any{"plan_id": id, "plan_digest": digest}); err != nil {
				return Event{}, err
			}
		} else {
			return fail("暂存目录缺少身份，资源已保留")
		}
	}
	jid, err := identity(job)
	if err != nil {
		return Event{}, err
	}
	if j["job_identity"] != nil && !same(j["job_identity"], jid) {
		return fail("暂存目录身份改变，拒绝修改")
	}
	j["job_identity"] = jid
	if err = atomicJSON(file, record); err != nil {
		return Event{}, err
	}
	payload := filepath.Join(job, "payload")
	published := false
	if exists(target) {
		tid, err := identity(target)
		if err != nil {
			return Event{}, err
		}
		published = same(j["payload_identity"], tid)
	}
	if !published {
		if !exists(target) && t["initial_identity"] != nil && j["empty_removal_intent"] != true {
			return fail("原目标目录已移除，请重新预览")
		}
		if exists(target) {
			tid, err := identity(target)
			if err != nil {
				return Event{}, err
			}
			if !same(tid, t["initial_identity"]) {
				return fail("目标目录已改变，拒绝覆盖")
			}
		}
		if j["payload_identity"] != nil {
			pid, err := identity(payload)
			if err != nil || !same(j["payload_identity"], pid) {
				return fail("暂存内容身份改变，拒绝覆盖")
			}
		}
		if err = parentRoot.mkdir(jobName + "/payload"); err != nil {
			return Event{}, err
		}
		pid, err := identity(payload)
		if err != nil {
			return Event{}, err
		}
		j["payload_identity"] = pid
		j["state"] = "downloading"
		if err = atomicJSON(file, record); err != nil {
			return Event{}, err
		}
		root, err := openDirectory(payload)
		if err != nil {
			return Event{}, err
		}
		missing := uint64(0)
		complete := true
		for _, a := range c.Assets {
			if !a.Directory && !valid(root, a) {
				missing += a.Size
				complete = false
			}
		}
		root.Close()
		if !complete {
			available, err := freeSpace(parent)
			if err != nil {
				return Event{}, err
			}
			if available < missing+16*1024*1024 {
				return fail("目标磁盘剩余空间不足，暂存资源已保留")
			}
			if err = e.deploy(ctx, c, payload, sink, false, filepath.Join(job, "spool")); err != nil {
				return Event{}, err
			}
		}
		if err = writeVersionFile(filepath.Join(payload, "config.ini"), c.Version); err != nil {
			return Event{}, err
		}
		if err = verifyPayload(payload, c); err != nil {
			return Event{}, err
		}
		for path, want := range map[string]any{parent: t["parent_identity"], job: j["job_identity"], payload: j["payload_identity"]} {
			got, err := identity(path)
			if err != nil || !same(got, want) {
				return fail("发布目录身份改变，未登记完成")
			}
		}
		if err = ctx.Err(); err != nil {
			return Event{}, err
		}
		j["state"] = "publishing"
		if err = atomicJSON(file, record); err != nil {
			return Event{}, err
		}
		if exists(target) {
			tid, err := identity(target)
			if err != nil || !same(tid, t["initial_identity"]) {
				return fail("目标目录已改变，拒绝覆盖")
			}
			if !emptyDir(target) {
				return fail("目标不再为空")
			}
			j["empty_removal_intent"] = true
			if err = atomicJSON(file, record); err != nil {
				return Event{}, err
			}
			if err = parentRoot.Remove(filepath.Base(target)); err != nil {
				return Event{}, err
			}
			if err = syncDir(parentRoot); err != nil {
				return Event{}, err
			}
		}
		if err = parentRoot.publish(jobName+"/payload", filepath.Base(target)); err != nil {
			return Event{}, err
		}
		j["state"] = "published_unregistered"
		if err = atomicJSON(file, record); err != nil {
			return Event{}, err
		}
	}
	if err = verifyPayload(target, c); err != nil {
		return Event{}, err
	}
	version, err := installedVersion(target)
	if err != nil {
		return Event{}, err
	}
	if version != c.Version {
		return fail("安装版本配置未通过校验")
	}
	tid, err := identity(target)
	if err != nil {
		return Event{}, err
	}
	if !same(tid, j["payload_identity"]) {
		return fail("已发布目录身份改变，未登记完成")
	}
	if err = e.Config.Register(cmd.Code, target); err != nil {
		return Event{}, err
	}
	j["state"] = "registered"
	if err = atomicJSON(file, record); err != nil {
		return Event{}, err
	}
	return installEvent(record, "install_result"), nil
}
