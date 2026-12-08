package shader

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"embed"
	"encoding/hex"
	"encoding/json"

	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// Only our tool sources/patches are embedded, never game assets or third-party binaries.
//
//go:embed firstbuild_tools/*
var firstBuildSources embed.FS

// FirstBuildOptions describes an installed game, not a prepared shader archive.
type FirstBuildOptions struct {
	Game, GameVersion, GameDir, Root string
}

type firstBuildTools struct{ Dotnet, Python, CC, CXX, Probe, Source string }
type firstBuildManifest struct {
	Version                             int
	Game, GameVersion, GameDir, Archive string
	Inputs                              []firstBuildInput
}
type firstBuildInput struct {
	Path           string
	Size, Modified int64
}

const firstBuildRevision = "v3"

// PrepareFirstBuild downloads/builds isolated tools, extracts the installed resources,
// and validates the resulting archive. It neither starts the game nor activates a library.
func PrepareFirstBuild(ctx context.Context, o FirstBuildOptions, progress func(Progress)) (ActivationInputs, error) {
	if progress == nil {
		progress = func(Progress) {}
	}
	var zero ActivationInputs
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return zero, fmt.Errorf("首次自动提取暂支持 Linux x86_64")
	}
	if o.Root == "" || !filepath.IsAbs(o.GameDir) || !filepath.IsAbs(o.Root) || filepath.Base(o.GameVersion) != o.GameVersion || o.GameVersion == "" {
		return zero, fmt.Errorf("首次构建缺少有效游戏目录、版本或缓存目录")
	}
	if _, ok := firstBuildGames[o.Game]; !ok {
		return zero, fmt.Errorf("尚未支持该游戏的自动提取")
	}
	if err := os.MkdirAll(o.Root, 0700); err != nil {
		return zero, err
	}
	lock, err := os.OpenFile(filepath.Join(o.Root, "prepare.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return zero, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return zero, fmt.Errorf("已有首次构建正在准备，请等待其完成")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	progress(Progress{Phase: "识别本机游戏资源"})
	inputs, err := scanFirstBuildInputs(ctx, o.Game, o.GameDir)
	if err != nil {
		return zero, err
	}
	tools, err := prepareFirstBuildTools(ctx, o.Root, progress)
	if err != nil {
		return zero, err
	}
	manifestPath := filepath.Join(o.Root, o.Game+"-"+o.GameVersion+".json")
	var previous firstBuildManifest
	if b, e := os.ReadFile(manifestPath); e == nil && json.Unmarshal(b, &previous) == nil && firstBuildSameInputs(previous, o, inputs) {
		if _, _, _, e = archive(previous.Archive); e == nil {
			return ActivationInputs{Archive: previous.Archive, Probe: tools.Probe}, nil
		}
	}
	workspace, err := os.MkdirTemp(o.Root, o.Game+"-"+o.GameVersion+"-")
	if err != nil {
		return zero, err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(workspace)
		}
	}()
	list := filepath.Join(workspace, "inputs.json")
	if err = atomicJSON(list, inputs); err != nil {
		return zero, err
	}
	progress(Progress{Phase: "提取并校验阶段组合（不启动游戏）", Total: len(inputs)})
	if err = runFirstBuildCommand(ctx, workspace, filepath.Join(workspace, "extraction.log"), firstBuildEnvironment(tools.Source), tools.Python, filepath.Join(tools.Source, "pipeline.py"), o.Game, list, workspace, tools.Dotnet, filepath.Join(tools.Source, "stages", "Stages.dll")); err != nil {
		// Preserve a bounded error log outside the disposable extraction workspace.
		logPath := filepath.Join(o.Root, o.Game+"-last-error.log")
		if b, e := os.ReadFile(filepath.Join(workspace, "extraction.log")); e == nil {
			if len(b) > 1024*1024 {
				b = b[len(b)-1024*1024:]
			}
			_ = os.WriteFile(logPath, b, 0600)
		}
		return zero, fmt.Errorf("资源提取未完成：%w；详情：%s", err, logPath)
	}
	after, err := scanFirstBuildInputs(ctx, o.Game, o.GameDir)
	if err != nil {
		return zero, err
	}
	m := firstBuildManifest{Version: 1, Game: o.Game, GameVersion: o.GameVersion, GameDir: o.GameDir, Archive: filepath.Join(workspace, "archive"), Inputs: inputs}
	if !firstBuildSameInputs(m, o, after) {
		return zero, fmt.Errorf("游戏资源在提取期间发生变化，请等待更新完成再构建")
	}
	if _, _, _, err = archive(m.Archive); err != nil {
		return zero, fmt.Errorf("提取归档校验失败：%w", err)
	}
	if err = atomicJSON(manifestPath, m); err != nil {
		return zero, err
	}
	success = true
	// Keep the validated archive and its evidence, remove intermediate raw dumps.
	for _, name := range []string{"layout", "normalized", "spool"} {
		_ = os.RemoveAll(filepath.Join(workspace, name))
	}
	return ActivationInputs{Archive: m.Archive, Probe: tools.Probe}, nil
}

func firstBuildSameInputs(m firstBuildManifest, o FirstBuildOptions, inputs []firstBuildInput) bool {
	if m.Version != 1 || m.Game != o.Game || m.GameVersion != o.GameVersion || m.GameDir != o.GameDir || len(m.Inputs) != len(inputs) {
		return false
	}
	for i := range inputs {
		if m.Inputs[i] != inputs[i] {
			return false
		}
	}
	// Never trust an arbitrary manifest path outside this private workspace.
	rel, e := filepath.Rel(o.Root, m.Archive)
	return e == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

func downloadFirstBuild(ctx context.Context, root, url, sum string, sha512sum bool) (string, error) {
	name := filepath.Join(root, "downloads", sum)
	hashFile := func() (bool, error) {
		f, e := os.Open(name)
		if e != nil {
			return false, e
		}
		defer f.Close()
		var h hash.Hash = sha256.New()
		if sha512sum {
			h = sha512.New()
		}
		_, e = io.Copy(h, f)
		return hex.EncodeToString(h.Sum(nil)) == sum, e
	}
	if ok, e := hashFile(); e == nil && ok {
		return name, nil
	}
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return "", err
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if e != nil {
		return "", e
	}
	client := &http.Client{Timeout: 30 * time.Minute}
	res, e := client.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("工具下载返回 HTTP %d：%s", res.StatusCode, url)
	}
	f, e := os.CreateTemp(filepath.Dir(name), "download-")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	var h hash.Hash = sha256.New()
	if sha512sum {
		h = sha512.New()
	}
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, 1024*1024*1024+1))
	ce := f.Close()
	if e != nil {
		return "", e
	}
	if ce != nil {
		return "", ce
	}
	if n > 1024*1024*1024 || hex.EncodeToString(h.Sum(nil)) != sum {
		return "", fmt.Errorf("工具下载哈希不符，未执行：%s", url)
	}
	if e = os.Rename(f.Name(), name); e != nil {
		return "", e
	}
	return name, nil
}

// Extract only regular files/directories, with bounded total size and no links.
func extractFirstBuildTar(ctx context.Context, reader io.Reader, dest string, strip bool) error {
	tr := tar.NewReader(reader)
	var total int64
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		h, e := tr.Next()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		name := filepath.ToSlash(h.Name)
		if strip {
			_, name, _ = strings.Cut(name, "/")
		}
		if name == "" {
			continue
		}
		clean := filepath.Clean(filepath.FromSlash(name))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("工具包路径越界")
		}
		target := filepath.Join(dest, clean)
		switch h.Typeflag {
		case tar.TypeDir:
			if e = os.MkdirAll(target, 0700); e != nil {
				return e
			}
		case tar.TypeReg, tar.TypeRegA:
			total += h.Size
			if h.Size < 0 || total > 4*1024*1024*1024 {
				return fmt.Errorf("工具包超过解压配额")
			}
			if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
				return e
			}
			mode := os.FileMode(0600)
			if h.Mode&0100 != 0 {
				mode = 0700
			}
			f, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if e != nil {
				return e
			}
			_, e = io.Copy(f, tr)
			ce := f.Close()
			if e != nil {
				return e
			}
			if ce != nil {
				return ce
			}
		case tar.TypeSymlink, tar.TypeLink:
			link := h.Linkname
			if filepath.IsAbs(link) || strings.HasPrefix(filepath.Clean(filepath.Join(filepath.Dir(clean), link)), "..") {
				return fmt.Errorf("工具包链接越界：%s", h.Name)
			}
			// Source archives contain optional CLI aliases/test links. Do not materialize them.
		default:
			return fmt.Errorf("工具包包含链接或特殊文件：%s", h.Name)
		}
	}
}
func unpackFirstBuild(ctx context.Context, archivePath, dest string, strip bool) error {
	f, e := os.Open(archivePath)
	if e != nil {
		return e
	}
	defer f.Close()
	gz, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer gz.Close()
	return extractFirstBuildTar(ctx, gz, dest, strip)
}

func firstBuildEnvironment(source string) []string {
	env := []string{}
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		if strings.HasPrefix(k, "HOYO_") || k == "LD_PRELOAD" || k == "LD_LIBRARY_PATH" || k == "PYTHONPATH" || k == "PYTHONHOME" {
			continue
		}
		env = append(env, v)
	}
	return append(env, "PYTHONPATH="+source, "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1")
}

// Commands run in a dedicated cgroup. Cancel stops that unit, never process names.
func runFirstBuildCommand(ctx context.Context, dir, logPath string, env []string, command string, args ...string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	log, e := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer log.Close()
	unit := fmt.Sprintf("hoyo-shader-prepare-%d-%d", os.Getpid(), time.Now().UnixNano())
	argv := []string{"--user", "--quiet", "--wait", "--pipe", "--collect", "--unit=" + unit, "--property=MemoryMax=4G", "--property=MemorySwapMax=0", "--property=CPUQuota=200%", "--property=Nice=15", "--property=RuntimeMaxSec=14400", "--property=TimeoutStopSec=3", "--working-directory=" + dir, "env", "-i"}
	argv = append(argv, env...)
	argv = append(argv, command)
	argv = append(argv, args...)
	cmd := exec.CommandContext(ctx, "systemd-run", argv...)
	cmd.Stdout = log
	cmd.Stderr = log
	e = cmd.Run()
	if ctx.Err() != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = exec.CommandContext(stopCtx, "systemctl", "--user", "stop", unit+".service").Run()
		return ctx.Err()
	}
	if e != nil {
		return fmt.Errorf("%s 执行失败：%w（%s）", filepath.Base(command), e, logPath)
	}
	return nil
}

func findFirstBuildCommand(name string) (string, bool) {
	p, e := exec.LookPath(name)
	return p, e == nil
}
func firstBuildCommandVersion(ctx context.Context, path string, args ...string) string {
	b, e := exec.CommandContext(ctx, path, args...).Output()
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
