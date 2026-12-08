package shader

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func prepareFirstBuildTools(ctx context.Context, root string, progress func(Progress)) (firstBuildTools, error) {
	t := firstBuildTools{Source: filepath.Join(root, "tools-"+firstBuildRevision)}
	// The marker is written only after all tools finish successfully. On failure the
	// next attempt rebuilds in a new workspace; partially prepared tools never run.
	marker := filepath.Join(t.Source, "tools.json")
	if b, e := os.ReadFile(marker); e == nil {
		if e = decodeFirstBuildTools(b, &t); e == nil {
			return t, nil
		}
	}
	workspace, e := os.MkdirTemp(root, "prepare-tools-")
	if e != nil {
		return t, e
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(workspace)
		}
	}()
	t.Source = workspace
	progress(Progress{Phase: "准备首次构建工具（下载到应用缓存）"})
	logPath := filepath.Join(root, "tool-prepare.log")
	env := firstBuildEnvironment(workspace)
	run := func(dir, command string, args ...string) error {
		return runFirstBuildCommand(ctx, dir, logPath, env, command, args...)
	}
	get := func(url, sum, dest string, strip bool) error {
		file, e := downloadFirstBuild(ctx, root, url, sum, false)
		if e != nil {
			return e
		}
		return unpackFirstBuild(ctx, file, dest, strip)
	}
	if path, found := findFirstBuildCommand("dotnet"); found && strings.Contains("\n"+firstBuildCommandVersion(ctx, path, "--list-sdks"), "\n9.") {
		t.Dotnet = path
	} else {
		progress(Progress{Phase: "下载 .NET SDK（仅缓存目录）"})
		archive, e := downloadFirstBuild(ctx, root, "https://builds.dotnet.microsoft.com/dotnet/Sdk/9.0.321/dotnet-sdk-9.0.321-linux-x64.tar.gz", "612bae8e90be6e69b65b904647b88a28d0d8c4d79ed4b208d9fdfa61ab34be57e6fd018ab46c3897dc08aad203380130e6af3e748f742a09aa11f8f189cab7e8", true)
		if e != nil {
			return t, e
		}
		dest := filepath.Join(root, "dotnet-9.0.321")
		if e = os.MkdirAll(dest, 0700); e != nil {
			return t, e
		}
		if e = unpackFirstBuild(ctx, archive, dest, false); e != nil {
			return t, e
		}
		t.Dotnet = filepath.Join(dest, "dotnet")
	}
	if p, found := findFirstBuildCommand("python3"); found {
		t.Python = p
	} else {
		dest := filepath.Join(workspace, "uv")
		if e = get("https://github.com/astral-sh/uv/releases/download/0.9.26/uv-x86_64-unknown-linux-gnu.tar.gz", "30ccbf0a66dc8727a02b0e245c583ee970bdafecf3a443c1686e1b30ec4939e8", dest, true); e != nil {
			return t, e
		}
		uv := filepath.Join(dest, "uv")
		pythonRoot := filepath.Join(root, "python")
		env = append(env, "UV_PYTHON_INSTALL_DIR="+pythonRoot, "UV_CACHE_DIR="+filepath.Join(root, "uv-cache"))
		if e = run(workspace, uv, "python", "install", "3.12.12", "--no-bin"); e != nil {
			return t, e
		}
		// uv owns the platform/runtime download checks; resolve only its managed Python.
		paths, _ := filepath.Glob(filepath.Join(pythonRoot, "cpython-3.12.12-*", "bin", "python3.12"))
		if len(paths) != 1 {
			return t, fmt.Errorf("下载的 Python 解释器未找到")
		}
		t.Python = paths[0]
	}
	// MinGW and native C++ can be reused. Otherwise a private Zig compiler supplies
	// both Windows probe cross-compilation and Linux native decoder compilation.
	cc, hasCC := findFirstBuildCommand("x86_64-w64-mingw32-gcc")
	cxx, hasCXX := findFirstBuildCommand("g++")
	nativeCC, hasNativeCC := findFirstBuildCommand("gcc")
	t.CC = cc
	t.CXX = cxx
	zig := ""
	if !hasCC || !hasCXX || !hasNativeCC {
		progress(Progress{Phase: "下载隔离编译器（不安装系统包）"})
		file, e := downloadFirstBuild(ctx, root, "https://ziglang.org/download/0.15.2/zig-x86_64-linux-0.15.2.tar.xz", "02aa270f183da276e5b5920b1dac44a63f1a49e55050ebde3aecc9eb82f93239", false)
		if e != nil {
			return t, e
		}
		if _, found := findFirstBuildCommand("xz"); !found {
			return t, fmt.Errorf("缺少 xz，无法展开隔离编译器；未安装系统包")
		}
		dest := filepath.Join(workspace, "zig")
		cmd := exec.CommandContext(ctx, "xz", "-dc", file)
		pipe, e := cmd.StdoutPipe()
		if e != nil {
			return t, e
		}
		if e = cmd.Start(); e != nil {
			return t, e
		}
		extractErr := extractFirstBuildTar(ctx, pipe, dest, true)
		if extractErr != nil {
			_ = cmd.Process.Kill()
		}
		waitErr := cmd.Wait()
		if extractErr != nil {
			return t, extractErr
		}
		if waitErr != nil {
			return t, waitErr
		}
		zig = filepath.Join(dest, "zig")
	}
	// Download exact source, preserve licenses and local changes beside the tools.
	progress(Progress{Phase: "下载并准备资源提取器源码"})
	upstream := filepath.Join(workspace, "upstream")
	if e = get("https://codeload.github.com/Escartem/AnimeStudio/tar.gz/76234e9f6f5a839504f41f9612719529fe2309a5", "ce9d4f5fdee592045171b87d97805fff46065724ec829a8f6ee1f3e124b74e82", upstream, true); e != nil {
		return t, e
	}
	entries, e := firstBuildSources.ReadDir("firstbuild_tools")
	if e != nil {
		return t, e
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		b, e := firstBuildSources.ReadFile("firstbuild_tools/" + entry.Name())
		if e != nil {
			return t, e
		}
		if e = os.WriteFile(filepath.Join(workspace, entry.Name()), b, 0600); e != nil {
			return t, e
		}
	}
	project := filepath.Join(upstream, "AnimeStudio", "AnimeStudio.csproj")
	projectBytes, err := os.ReadFile(project)
	if err != nil {
		return t, err
	}
	projectBytes = []byte(strings.ReplaceAll(string(projectBytes), `<PackageReference Include="MessagePack" Version="3.1.4" />`, `<PackageReference Include="MessagePack" Version="3.1.12" />`))
	if err = os.WriteFile(project, projectBytes, 0600); err != nil {
		return t, err
	}
	if e = run(workspace, t.Python, filepath.Join(workspace, "apply_patch.py"), upstream, filepath.Join(workspace, "animestudio.patch")); e != nil {
		return t, e
	}
	native := filepath.Join(workspace, "native")
	if e = os.MkdirAll(native, 0700); e != nil {
		return t, e
	}
	progress(Progress{Phase: "编译仅解码组件与构建探针"})
	decoder := filepath.Join(upstream, "AnimeStudio.Ooz")
	args := []string{"-O1", "-fPIC", "-shared", "-DOOZ_DYNAMIC", "-DOOZ_BUILD_DLL=1", "-Wl,--no-undefined", "-I" + filepath.Join(decoder, "simde"), filepath.Join(decoder, "kraken.cpp"), filepath.Join(decoder, "bitknit.cpp"), filepath.Join(decoder, "lzna.cpp"), "-o", filepath.Join(native, "AnimeStudio.Ooz.dll.so")}
	compiler := t.CXX
	if !hasCXX {
		compiler = zig
		args = append([]string{"c++"}, args...)
	}
	if e = run(workspace, compiler, args...); e != nil {
		return t, e
	}
	// Do not compile or link compression sources with educational-only notices.
	for _, component := range []struct{ name, url, sum string }{
		{"lz4", "https://codeload.github.com/lz4/lz4/tar.gz/refs/tags/v1.10.0", "537512904744b35e232912055ccf8ec66d768639ff3abe5788d90d792ec5f48b"},
		{"zstd", "https://codeload.github.com/facebook/zstd/tar.gz/refs/tags/v1.5.7", "37d7284556b20954e56e1ca85b80226768902e2edabd3b649e9e72c0c9012ee3"},
	} {
		dir := filepath.Join(workspace, component.name)
		if e = get(component.url, component.sum, dir, true); e != nil {
			return t, e
		}
		args = []string{"-shared", "-fPIC", "-O1"}
		var files []string
		if component.name == "lz4" {
			files = []string{filepath.Join(dir, "lib", "lz4.c")}
		} else {
			for _, sub := range []string{"common", "decompress"} {
				rows, _ := filepath.Glob(filepath.Join(dir, "lib", sub, "*.c"))
				files = append(files, rows...)
			}
			args = append(args, "-DZSTD_DISABLE_ASM")
		}
		args = append(args, "-Wl,-soname,lib"+component.name+".so.1")
		args = append(args, files...)
		args = append(args, "-o", filepath.Join(native, "lib"+component.name+".so.1"))
		compiler = nativeCC
		if !hasNativeCC {
			compiler = zig
			args = append([]string{"cc"}, args...)
		}
		if e = run(workspace, compiler, args...); e != nil {
			return t, e
		}
	}
	t.Probe = filepath.Join(workspace, "compile_pairs.exe")
	args = []string{"-O2", filepath.Join(workspace, "compile_pairs.c"), "-o", t.Probe, "-ld3d11", "-ldxgi", "-lole32"}
	compiler = t.CC
	if !hasCC {
		compiler = zig
		args = append([]string{"cc", "-target", "x86_64-windows-gnu"}, args...)
	}
	if e = run(workspace, compiler, args...); e != nil {
		return t, e
	}
	progress(Progress{Phase: "构建资源提取器（首次准备）"})
	if e = run(workspace, t.Dotnet, "publish", filepath.Join(workspace, "Stages.csproj"), "-o", filepath.Join(workspace, "stages"), "-p:AnimeStudioDir="+upstream, "-p:TargetFrameworks=net9.0", "-p:RuntimeIdentifier=linux-x64", "--self-contained", "false"); e != nil {
		return t, e
	}
	// No upstream prebuilt Ooz/FBX or other native DLLs are copied into the runnable extractor.
	for _, name := range []string{"AnimeStudio.Ooz.dll", "AnimeStudio.FBXNative.dll"} {
		_ = os.Remove(filepath.Join(workspace, "stages", name))
	}
	if e = atomicJSON(filepath.Join(workspace, "tools.json"), t); e != nil {
		return t, e
	}
	// Store an indirection marker: runtime paths remain within the unique completed workspace.
	if e = os.MkdirAll(filepath.Dir(marker), 0700); e != nil {
		return t, e
	}
	if e = atomicJSON(marker, t); e != nil {
		return t, e
	}
	ok = true
	return t, nil
}

func decodeFirstBuildTools(b []byte, t *firstBuildTools) error {
	if err := json.Unmarshal(b, t); err != nil {
		return err
	}
	for _, p := range []string{t.Dotnet, t.Python, t.Probe, filepath.Join(t.Source, "stages", "Stages.dll"), filepath.Join(t.Source, "pipeline.py")} {
		st, e := os.Stat(p)
		if e != nil {
			return e
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("首次构建工具文件无效")
		}
	}
	return nil
}
