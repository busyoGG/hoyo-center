// Package shader runs opt-in, isolated D3D11 prewarm jobs. It never edits launch profiles.
package shader

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Options struct {
	Archive, Probe, Tool, GameVersion, Driver, CacheRoot, DataRoot string
	Game                                                           string
	SeedLibrary                                                    string
}
type Identity struct {
	Backend         string `json:"backend,omitempty"`
	D3D12SHA256     string `json:"d3d12_sha256,omitempty"`
	D3D12CoreSHA256 string `json:"d3d12core_sha256,omitempty"`
	Game            string `json:"game"`
	Version         int    `json:"version"`
	GameVersion     string `json:"game_version"`
	ArchiveSHA256   string `json:"archive_sha256"`
	Tool            string `json:"tool"`
	WineSHA256      string `json:"wine_sha256"`
	D3D11SHA256     string `json:"d3d11_sha256"`
	DXGISHA256      string `json:"dxgi_sha256"`
	Driver          string `json:"driver"`
	ProbeSHA256     string `json:"probe_sha256"`
}
type Result struct {
	Coverage              string            `json:"coverage,omitempty"`
	VerificationBatchSize int               `json:"verification_batch_size,omitempty"`
	RebatchSourceSize     int               `json:"rebatch_source_size,omitempty"`
	BatchSize             int               `json:"batch_size,omitempty"`
	LibraryFiles          map[string]string `json:"library_files,omitempty"`
	State                 string            `json:"state"`
	Key                   string            `json:"key"`
	Identity              Identity          `json:"identity"`
	Chains                int               `json:"chains"`
	Directory             string            `json:"directory"`
	Message               string            `json:"message,omitempty"`
	Finished              time.Time         `json:"finished"`
}
type Progress struct {
	Phase       string
	Done, Total int
}

func digest(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func atomicJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".state-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func copyFile(src, dst string) error {
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	ce := out.Close()
	if e != nil {
		return e
	}
	return ce
}

var hashPattern = regexp.MustCompile("^[a-f0-9]{64}$")

// archive combines ordinary stages and verified special-stage chains, not arbitrary PSOs.
func archive(root string) ([]string, map[string]string, string, error) {
	var b []byte
	for _, name := range []string{"ordinary-stages.txt", "pre-raster-chains.txt"} {
		part, e := os.ReadFile(filepath.Join(root, name))
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return nil, nil, "", e
		}
		b = append(b, part...)
		b = append(b, 10)
	}
	lines := strings.FieldsFunc(string(b), func(r rune) bool { return r == '\n' || r == '\r' })
	if len(lines) == 0 {
		return nil, nil, "", fmt.Errorf("阶段组合归档为空")
	}
	files := map[string]string{}
	seen := map[string]bool{}
	h := sha256.New()
	for _, line := range lines {
		parts := strings.Fields(line)
		stages := make([]string, 0, len(parts))
		for _, p := range parts {
			stage, hash, ok := strings.Cut(p, "=")
			if !ok || !hashPattern.MatchString(hash) {
				return nil, nil, "", fmt.Errorf("无效阶段引用")
			}
			stages = append(stages, stage)
			if _, ok = files[hash]; !ok {
				path := filepath.Join(root, hash+".dxbc")
				actual, err := digest(path)
				if err != nil {
					return nil, nil, "", err
				}
				if actual != hash {
					return nil, nil, "", fmt.Errorf("DXBC 哈希不匹配：%s", hash)
				}
				files[hash] = path
			}
		}
		shape := strings.Join(stages, ",")
		if shape != "vs,hs,ds" && shape != "vs,hs,ds,gs" && shape != "vs,gs" && shape != "vs" && shape != "ps" && shape != "cs" && shape != "vs,ps" && shape != "vs,gs,ps" && shape != "vs,hs,ds,ps" && shape != "vs,hs,ds,gs,ps" {
			return nil, nil, "", fmt.Errorf("不支持的阶段链：%s", shape)
		}
		if seen[line] {
			return nil, nil, "", fmt.Errorf("重复阶段链")
		}
		seen[line] = true
	}
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Fprintln(h, l)
	}
	if marker, err := os.ReadFile(filepath.Join(root, "backend.json")); err == nil {
		h.Write(marker)
	} else if !os.IsNotExist(err) {
		return nil, nil, "", err
	}
	return lines, files, hex.EncodeToString(h.Sum(nil)), nil
}
func normalize(o Options) (Options, Identity, []string, map[string]string, error) {
	var id Identity
	var e error
	if o.Game == "" {
		o.Game = "hk4e"
	}
	switch o.Game {
	case "hk4e", "bh3", "hkrpg", "hyg":
	case "nap":
		dx11, err := napDX11Archive(o.Archive)
		if err != nil {
			return o, id, nil, nil, err
		}
		if dx11 {
			break
		}
		if _, e := os.Stat(filepath.Join(o.Archive, "graphics.json")); e == nil {
			return normalizeGraphics(o)
		}
		return normalizeCompute(o)
	default:
		return o, id, nil, nil, fmt.Errorf("未知游戏：%s", o.Game)
	}
	for _, p := range []*string{&o.Archive, &o.Probe, &o.Tool, &o.CacheRoot, &o.DataRoot} {
		*p, e = filepath.Abs(*p)
		if e != nil {
			return o, id, nil, nil, e
		}
	}
	lines, files, hash, e := archive(o.Archive)
	if e != nil {
		return o, id, nil, nil, e
	}
	if !regexp.MustCompile("^[0-9]+([.][0-9]+){1,3}$").MatchString(o.GameVersion) {
		return o, id, nil, nil, fmt.Errorf("需要明确归档对应的游戏版本")
	}
	id = Identity{Game: o.Game, Version: 2, GameVersion: o.GameVersion, ArchiveSHA256: hash, Tool: o.Tool, Driver: o.Driver}
	if o.Game == "nap" {
		id.Backend = D3D11Backend
		id.Version = 3
	}
	paths := []string{filepath.Join(o.Tool, "files/bin/wine"), filepath.Join(o.Tool, "files/lib/wine/dxvk/x86_64-windows/d3d11.dll"), filepath.Join(o.Tool, "files/lib/wine/dxvk/x86_64-windows/dxgi.dll"), o.Probe}
	targets := []*string{&id.WineSHA256, &id.D3D11SHA256, &id.DXGISHA256, &id.ProbeSHA256}
	for i, p := range paths {
		*targets[i], e = digest(p)
		if e != nil {
			return o, id, nil, nil, e
		}
	}
	if id.Driver == "" {
		return o, id, nil, nil, fmt.Errorf("缺少 GPU／驱动身份")
	}
	return o, id, lines, files, nil
}
func Key(id Identity) string {
	b, _ := json.Marshal(id)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Run publishes ready.json only after all batches complete, primary warm misses are zero,
// and every read-only FOZ remains unchanged. Cancel/failure never publishes a ready library.
func Run(ctx context.Context, o Options, progress func(Progress)) (result Result, err error) {
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if o.CacheRoot == "" || o.DataRoot == "" {
		return result, fmt.Errorf("缺少隔离存储目录")
	}
	o, id, lines, files, err := normalize(o)
	if err != nil {
		return result, err
	}
	if o.CacheRoot == "" || o.DataRoot == "" {
		return result, fmt.Errorf("缺少隔离存储目录")
	}
	if _, err = checkTaskStages(ctx, id, lines, files); err != nil {
		return result, err
	}
	if progress == nil {
		progress = func(Progress) {}
	}
	if err = os.MkdirAll(o.CacheRoot, 0700); err != nil {
		return result, err
	}
	lock, err := os.OpenFile(filepath.Join(o.CacheRoot, "task.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return result, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return result, fmt.Errorf("已有着色器预热任务正在运行")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	key := Key(id)
	dir, err := os.MkdirTemp(o.CacheRoot, key[:12]+"-run-")
	if err != nil {
		return result, err
	}
	result = Result{State: "building", BatchSize: newTaskBatchSize(), Key: key, Identity: id, Chains: len(lines), Directory: dir}
	if id.Backend == D3D11Backend {
		result.Coverage = "D3D11 resource programs and exact special chains; runtime material/state coverage not proven"
	}
	if id.Backend == computeBackend {
		result.Coverage = "compute-only; graphics and runtime special bindings not covered"
	}
	if id.Backend == graphicsBackend {
		result.Coverage = "graphics PSO from a read-only runtime capture; pipelines absent from the capture stay uncovered"
	}
	if os.Getenv("HOYO_SHADER_RESOURCE_PROFILE") == "fast" || id.Backend == computeBackend || id.Backend == graphicsBackend {
		result.VerificationBatchSize = len(lines)
	}
	defer func() {
		result.Finished = time.Now()
		if err != nil {
			result.State = "failed"
			result.Message = err.Error()
			if errors.Is(err, context.Canceled) {
				result.State = "canceled"
			}
		}
		writeErr := atomicJSON(filepath.Join(dir, "task.json"), result)
		if err == nil {
			err = writeErr
		}
	}()
	if err = atomicJSON(filepath.Join(dir, "task.json"), result); err != nil {
		return result, err
	}
	// Preserve the content-addressed source independently of driver cache rebuilds.
	archiveDir := filepath.Join(o.DataRoot, o.Game, id.GameVersion, id.ArchiveSHA256)
	if err = os.MkdirAll(archiveDir, 0700); err != nil {
		return result, err
	}
	if err = preserveTaskArchive(ctx, o, id, dir, archiveDir, lines, files); err != nil {
		return result, err
	}
	if err = snapshotTaskInputs(ctx, dir, files); err != nil {
		return result, err
	}
	if id.Backend == computeBackend {
		_, _, hash, e := computeArchive(dir)
		if e != nil {
			return result, e
		}
		if hash != id.ArchiveSHA256 {
			return result, fmt.Errorf("计算归档复制期间发生变化")
		}
	}
	if id.Backend == graphicsBackend {
		_, _, hash, e := graphicsArchive(dir)
		if e != nil {
			return result, e
		}
		if hash != id.ArchiveSHA256 {
			return result, fmt.Errorf("图形归档复制期间发生变化")
		}
	}
	for src, name := range taskToolFiles(o, id) {
		if err = copyFile(src, filepath.Join(dir, name)); err != nil {
			return result, err
		}
	}
	progress(Progress{"初始化隔离环境", 0, len(lines)})
	if err = execute(ctx, dir, o.Tool, "init", nil); err != nil {
		return result, err
	}
	seeded := map[string]bool{}
	if o.SeedLibrary != "" {
		progress(Progress{"复用已验证的冷缓存", 0, len(lines)})
		seeded, err = seedColdLibrary(ctx, o.SeedLibrary, dir, id, lines)
		if err != nil {
			return result, err
		}
	}
	for start := 0; start < len(lines); start += result.BatchSize {
		end := min(start+result.BatchSize, len(lines))
		name := fmt.Sprintf("batch-%04d.txt", start)
		if err = os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(lines[start:end], "\n")+"\n"), 0600); err != nil {
			return result, err
		}
		compileName, compileCount := name, end-start
		if len(seeded) > 0 {
			var delta []string
			for _, line := range lines[start:end] {
				if !seeded[line] {
					delta = append(delta, line)
				}
			}
			if len(delta) == 0 {
				continue
			}
			compileName = "delta-" + name
			compileCount = len(delta)
			if err = os.WriteFile(filepath.Join(dir, compileName), []byte(strings.Join(delta, "\n")+"\n"), 0600); err != nil {
				return result, err
			}
		}
		progress(Progress{"编译", start, len(lines)})
		if err = execute(ctx, dir, o.Tool, "cold", []string{compileName, "--stock-zero"}); err != nil {
			return result, err
		}
		if err = checkLog(filepath.Join(dir, "cold-"+compileName+".log"), compileCount, false); err != nil {
			return result, err
		}
	}
	if err = verifyBatches(ctx, dir, o.Tool, len(lines), progress); err != nil {
		return result, err
	}
	// Detect a changed compatibility tool instead of publishing under a stale identity.
	_, current, _, _, e := normalize(o)
	if e != nil {
		return result, e
	}
	if Key(current) != key {
		return result, fmt.Errorf("任务期间兼容工具或归档发生变化，请重建")
	}
	driver, e := DriverIdentity(ctx)
	if e != nil {
		return result, e
	}
	if driver != id.Driver {
		return result, fmt.Errorf("GPU／驱动身份变化，请重建")
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	result.LibraryFiles, err = LibraryHashes(dir)
	if err != nil {
		return result, err
	}
	result.State = "ready"
	result.Finished = time.Now()
	if err = atomicJSON(filepath.Join(dir, "ready.json"), result); err != nil {
		return result, err
	}
	progress(Progress{"已验证（未启用）", len(lines), len(lines)})
	return result, nil
}

var resultRE = regexp.MustCompile("RESULT total=([0-9]+) failed=([0-9]+)")
var statsRE = regexp.MustCompile("hits = ([0-9]+), misses = ([0-9]+)")

func checkLog(path string, total int, warm bool) error {
	b, e := readRepairFile(path, 16*1024*1024)
	if e != nil {
		return e
	}
	s := string(b)
	results := resultRE.FindAllStringSubmatch(s, -1)
	if len(results) != 1 || results[0][1] != strconv.Itoa(total) || results[0][2] != "0" || strings.Contains(s, "err:") || strings.Contains(s, " FAIL ") {
		return fmt.Errorf("编译未完整成功，查看 %s", path)
	}
	if warm {
		hasHits := false
		for _, m := range statsRE.FindAllStringSubmatch(s, -1) {
			h, he := strconv.ParseUint(m[1], 10, 64)
			n, ne := strconv.ParseUint(m[2], 10, 64)
			if he != nil || ne != nil {
				return fmt.Errorf("无效缓存计数，查看 %s", path)
			}
			if n != 0 {
				return fmt.Errorf("着色器／辅助缓存未完全命中，查看 %s", path)
			}
			hasHits = hasHits || h > 0
		}
		if !hasHits {
			return fmt.Errorf("缺少有效缓存命中证据，查看 %s", path)
		}
	}
	return nil
}
func prepareReadOnly(dir string) (map[string]string, error) {
	// Only task-owned copies are refreshed, never an enabled/published library.
	if _, e := os.Stat(filepath.Join(dir, "ready.json")); e == nil {
		return nil, fmt.Errorf("不可刷新已发布的只读库")
	}
	if e := os.RemoveAll(filepath.Join(dir, "warm")); e != nil {
		return nil, e
	}

	before := map[string]string{}
	e := filepath.WalkDir(filepath.Join(dir, "cold"), func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("缓存库不可包含符号链接：%s", p)
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("缓存库包含非普通文件：%s", p)
		}
		if !strings.HasPrefix(d.Name(), "foz_cache") || !strings.HasSuffix(d.Name(), ".foz") {
			return nil
		}
		rel, e := filepath.Rel(filepath.Join(dir, "cold"), p)
		if e != nil {
			return e
		}
		dst := filepath.Join(dir, "warm", filepath.Dir(rel), strings.Replace(d.Name(), "foz_cache", "hoyo_pairs", 1))
		if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
			return e
		}
		if e = copyFile(p, dst); e != nil {
			return e
		}
		h, e := digest(dst)
		before[dst] = h
		return e
	})
	if e != nil {
		return nil, e
	}
	if len(before) == 0 {
		return nil, fmt.Errorf("原装 DXVK 未生成 FOZ 预热库")
	}
	return before, nil
}

// Commands are confined to a transient cgroup, not to a process-name kill list.
func execute(ctx context.Context, dir, tool, phase string, args []string) error {
	switch phase {
	case "init", "cold", "warm":
	default:
		return fmt.Errorf("未知预热执行阶段：%s", phase)
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	initial, e := memory()
	if e != nil {
		return e
	}
	if initial["MemAvailable"] < 6*1024*1024 {
		return fmt.Errorf("可用内存不足 6 GiB，未启动探针")
	}
	unit := fmt.Sprintf("hoyo-shader-%d", time.Now().UnixNano())
	name := "init"
	if len(args) > 0 {
		name = args[0]
	}
	log, e := os.OpenFile(filepath.Join(dir, phase+"-"+name+".log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer log.Close()
	compilerThreads, memoryLimit, cpuQuota := "1", "1500M", "100%"
	if os.Getenv("HOYO_SHADER_RESOURCE_PROFILE") == "fast" {
		compilerThreads, memoryLimit, cpuQuota = "20", "16G", "2000%"
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "HOYO_WINESERVER=" + filepath.Join(tool, "files/bin/wineserver"), "WINEPREFIX=" + filepath.Join(dir, "prefix"), "WINEDEBUG=-all", "WINEDLLOVERRIDES=d3d11,dxgi=n;winemenubuilder.exe=d", "DXVK_SHADER_CACHE=0", "DXVK_CONFIG=dxvk.numCompilerThreads = " + compilerThreads, "DXVK_LOG_PATH=" + dir, "MESA_SHADER_CACHE_SHOW_STATS=true", "DXVK_FILTER_DEVICE_NAME=AMD Radeon RX 7900 XT"}
	probe := "compile_pairs.exe"
	var task Result
	if blob, readErr := os.ReadFile(filepath.Join(dir, "task.json")); readErr == nil {
		if e = json.Unmarshal(blob, &task); e != nil {
			return e
		}
	}
	if task.Identity.Backend == graphicsBackend {
		probe = "compile_graphics.exe"
		if e = os.MkdirAll(filepath.Join(dir, "vkd3d-"+phase), 0700); e != nil {
			return e
		}
		args = append([]string{}, args...)
		if len(args) > 1 && args[len(args)-1] == "--stock-zero" {
			args = args[:len(args)-1]
		}
		env = append(env, "WINEDLLOVERRIDES=d3d12,d3d12core,dxgi=n;winemenubuilder.exe=d", "VKD3D_DEBUG=info", "VKD3D_SHADER_CACHE_PATH="+filepath.Join(dir, "vkd3d-"+phase))
	}
	if task.Identity.Backend == computeBackend {
		probe = "compile_compute.exe"
		if e = os.MkdirAll(filepath.Join(dir, "vkd3d-"+phase), 0700); e != nil {
			return e
		}
		args = append([]string{}, args...)
		if len(args) > 1 && args[len(args)-1] == "--stock-zero" {
			args = args[:len(args)-1]
		}
		env = append(env, "WINEDLLOVERRIDES=d3d12,d3d12core,dxgi=n;winemenubuilder.exe=d", "VKD3D_DEBUG=info", "VKD3D_SHADER_CACHE_PATH="+filepath.Join(dir, "vkd3d-"+phase))
	}
	wine := filepath.Join(tool, "files/bin/wine")
	var command []string
	switch phase {
	case "init":
		env = append(env, "MESA_SHADER_CACHE_DIR="+filepath.Join(dir, "init-cache"))
		command = []string{wine, "wineboot", "-u"}
	case "cold":
		env = append(env, "MESA_SHADER_CACHE_DIR="+filepath.Join(dir, "cold"), "MESA_DISK_CACHE_SINGLE_FILE=1")
		command = append([]string{wine, probe}, args...)
	case "warm":
		// Each fresh process must prove RO-library hits, not a prior batch's writes.
		if e = resetVerificationWrites(dir); e != nil {
			return e
		}
		env = append(env, "MESA_SHADER_CACHE_DIR="+filepath.Join(dir, "warm"), "MESA_DISK_CACHE_DATABASE=1", "MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ=1", "MESA_DISK_CACHE_READ_ONLY_FOZ_DBS=hoyo_pairs")
		trace := []string{"strace", "--seccomp-bpf", "-f", "-e", "trace=openat", "-o", filepath.Join(dir, "open-"+name+".log")}
		paths, err := filepath.Glob(filepath.Join(dir, "warm", "*", "*", "*", "hoyo_pairs*.foz"))
		if err != nil {
			return err
		}
		for _, path := range paths {
			trace = append(trace, "--trace-path", path)
		}
		command = append(append(trace, wine, probe), args...)
	}
	runtimeLimit := 180
	if phase == "warm" || strings.HasPrefix(name, "verify-batch-") {
		if input, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			runtimeLimit = max(runtimeLimit, 180+45*((strings.Count(string(input), "\n")+4095)/4096))
		}
	}
	argv := []string{"--user", "--quiet", "--wait", "--pipe", "--collect", "--unit=" + unit, "--property=MemoryMax=" + memoryLimit, "--property=MemorySwapMax=0", "--property=CPUQuota=" + cpuQuota, "--property=Nice=15", "--property=RuntimeMaxSec=" + strconv.Itoa(runtimeLimit), "--property=TimeoutStopSec=3", "--working-directory=" + dir, "env", "-i"}
	argv = append(argv, env...)
	if os.Getenv("HOYO_SHADER_RESOURCE_PROFILE") == "fast" {
		// Installed xvfb-run uses displayfd readiness; avoid a fixed startup sleep.
		argv = append(argv, "xvfb-run", "-d", "-w", "0")
	} else {
		argv = append(argv, "xvfb-run", "-a")
	}
	// Wine services outlive wineboot/probe; finish only this isolated Prefix before Xvfb exits.
	argv = append(argv, "bash", "-c", `"$@"; rc=$?; "$HOYO_WINESERVER" -k; "$HOYO_WINESERVER" -w; exit "$rc"`, "hoyo-isolated")
	argv = append(argv, command...)
	cmd := exec.Command("systemd-run", argv...)
	cmd.Stdout = log
	cmd.Stderr = log
	if e = cmd.Start(); e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	baseline := initial
	samples, _ := os.OpenFile(filepath.Join(dir, "memory.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if samples != nil {
		defer samples.Close()
	}
	record := func(m map[string]uint64) {
		if samples != nil {
			_ = json.NewEncoder(samples).Encode(map[string]any{"time": time.Now(), "unit": unit, "available_kib": m["MemAvailable"], "gpu_active_kib": m["GPUActive"]})
		}
	}
	record(baseline)
	stop := func() {
		c, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = exec.CommandContext(c, "systemctl", "--user", "stop", unit).Run()
	}
	for {
		select {
		case e = <-done:
			// Empty services can linger while Wine housekeeping exits; stop only our unit.
			stop()
			if e != nil {
				return fmt.Errorf("%s 失败：%w（%s）", phase, e, log.Name())
			}
			if phase == "warm" {
				b, e := os.ReadFile(filepath.Join(dir, "open-"+name+".log"))
				if e != nil {
					return e
				}
				if !confirmedReadOnlyLibraryOpen(b, filepath.Join(dir, "warm")) {
					return fmt.Errorf("未确认只读库以只读方式打开")
				}
			}
			return nil
		case <-ctx.Done():
			stop()
			<-done
			return ctx.Err()
		case <-ticker.C:
			now, e := memory()
			if e != nil {
				stop()
				<-done
				return fmt.Errorf("无法继续监测内存，已仅停止预热任务：%w", e)
			}
			record(now)
			if now["MemAvailable"] < 6*1024*1024 || now["GPUActive"] > baseline["GPUActive"]+2*1024*1024 {
				stop()
				<-done
				return fmt.Errorf("内存达到停止阈值，已仅停止预热任务")
			}
		}
	}
}
func memory() (map[string]uint64, error) {
	f, e := os.Open("/proc/meminfo")
	if e != nil {
		return nil, e
	}
	defer f.Close()
	m := map[string]uint64{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		p := strings.Fields(s.Text())
		if len(p) >= 2 {
			n, _ := strconv.ParseUint(p[1], 10, 64)
			m[strings.TrimSuffix(p[0], ":")] = n
		}
	}
	return m, s.Err()
}

// Remove only the task-owned verification database, preserving the RO FOZ files.
func resetVerificationWrites(dir string) error {
	warm := filepath.Join(dir, "warm")
	st, err := os.Lstat(warm)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("验证目录必须为任务自己的目录")
	}
	return os.RemoveAll(filepath.Join(warm, "mesa_shader_cache_db"))
}
