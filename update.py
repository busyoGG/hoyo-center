#!/usr/bin/env python3
"""Configurable updater for locally installed miHoYo games.

Game directories come from games.json, not from source code.
Chunk spooling, logs, temp files and config backups all stay under workDir.
Default mode is dry-run; use --apply only after reviewing the dry run.
"""
from __future__ import annotations

import argparse
import configparser
from contextvars import ContextVar
from collections.abc import Callable
import json
import math
import os
import re
import shutil
import stat
import uuid
import subprocess
import sys
from collections import deque
from datetime import datetime
from pathlib import Path

BASE = Path(__file__).resolve().parent
CONFIG_PATH = BASE / "config.json"


def load_json(path: Path):
    with path.open(encoding="utf-8") as fh:
        return json.load(fh)


CFG = load_json(CONFIG_PATH) if CONFIG_PATH.exists() else {}
REGION = CFG.get("region", "cn")
SOPHON_REGION = CFG.get("sophonRegion", "CNREL" if REGION == "cn" else "OSREL")
WORK = Path(CFG.get("workDir", str(BASE)))
LOGS = WORK / "logs"
FULL = Path(CFG.get("fullDir", str(WORK / "full")))
SPOOL = Path(CFG.get("spoolDir", str(WORK / "chunks")))
UPDATE_TEMP = Path(CFG.get("tempUpdateDir") or (WORK / "update-temp"))
GAMES_FILE = WORK / CFG.get("gamesFile", "games.json")
BIN = Path(CFG.get("hoyodown", str(BASE / "hoyodown")))
GAMES = load_json(GAMES_FILE) if GAMES_FILE.exists() else []

_SRC_DIR = BASE / "HoyoDown" / "cmd" / "hoyodown"
GAME_IDS = set()
if _SRC_DIR.exists():
    for _f in _SRC_DIR.glob("*.go"):
        GAME_IDS.update(re.findall(r"\"([A-Za-z0-9]{10})\"", _f.read_text(encoding="utf-8")))


def redact(text: str) -> str:
    for value in GAME_IDS:
        text = text.replace(value, "<id>")
    return text


def log(line: str) -> None:
    LOGS.mkdir(parents=True, exist_ok=True)
    stamp = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    with (LOGS / "update.log").open("a", encoding="utf-8") as fh:
        fh.write(f"[{stamp}] {line}\n")


PROGRESS_CALLBACK: ContextVar[Callable[[dict], None] | None] = ContextVar("progress_callback", default=None)


def progress_event(line: str) -> dict | None:
    try:
        event = json.loads(line)
    except (ValueError, TypeError):
        return None
    if not isinstance(event, dict) or event.get("type") != "progress":
        return None
    if event.get("phase") not in ("prepare", "download", "verify", "install"):
        return None
    if event.get("unit") not in ("bytes", "chunks"):
        return None
    for field in ("completed", "total"):
        if type(event.get(field)) is not int or event[field] < 0:
            return None
    if event["total"] and event["completed"] > event["total"]:
        return None
    result = {key: event[key] for key in ("type", "phase", "completed", "total", "unit")}
    if "speed_bps" in event:
        speed = event["speed_bps"]
        if type(speed) not in (int, float) or not math.isfinite(speed) or speed < 0:
            return None
        result["speed_bps"] = speed
    if "reused_bytes" in event:
        reused = event["reused_bytes"]
        if type(reused) is not int or reused < 0 or reused > event["completed"]:
            return None
        result["reused_bytes"] = reused
    return result


def cache_scope(code: str, version: str) -> Path:
    for value in (code, version, SOPHON_REGION):
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]*", value) or value in (".", ".."):
            raise ValueError("无效的游戏缓存标识")
    return SPOOL / code / version / SOPHON_REGION


def cache_environment(args: list[str], code: str | None = None) -> dict[str, str]:
    env = {k: v for k, v in os.environ.items()
           if not k.startswith("HOYODOWN_CACHE_") and k != "HOYODOWN_LEGACY_SPOOL_DIR"}
    env["HOYODOWN_SPOOL_DIR"] = str(SPOOL)
    env["HOYODOWN_TEMP_UPDATE_DIR"] = str(UPDATE_TEMP)
    if len(args) >= 6 and args[:2] in (["sophon", "update"], ["sophon", "full"]):
        code = code or next((g["code"] for g in GAMES if g["code"] == args[2]), None)
        if code is not None:
            target = args[5] if args[1] == "update" else args[4]
            scope = cache_scope(code, target)
            if args[1] == "full" and "--cache-only" in args:
                scope = scope / "full"
            env.update(HOYODOWN_SPOOL_DIR=str(scope), HOYODOWN_LEGACY_SPOOL_DIR=str(SPOOL),
                       HOYODOWN_TEMP_UPDATE_DIR=str(UPDATE_TEMP / code / target / SOPHON_REGION),
                       HOYODOWN_CACHE_GAME=code, HOYODOWN_CACHE_VERSION=target,
                       HOYODOWN_CACHE_NAME=next((g.get("name", code) for g in GAMES if g["code"] == code), code),
                       HOYODOWN_CACHE_REGION=SOPHON_REGION, HOYODOWN_CACHE_FROM=args[4] if args[1] == "update" else "")
    return env


def subprocess_timeout(args: list[str]) -> int | None:
    """Bound read-only queries only; never kill a download that is already writing.

    A killed streaming download leaves a partially replaced game directory whose
    version marker was never updated, so any command that can write files runs
    without a fixed deadline.
    """
    if "--cache-status" in args:
        return 600
    if "--dry-run" in args:
        return 120
    action = args[:2]
    if action and action[0] in ("sophon", "install"):
        return None
    return 30


def run_hoyo(args: list[str], secret: str | None = None, stdin_data: str | None = None, log_output: bool = True, *, cache_code: str | None = None) -> str:
    env = cache_environment(args, cache_code)
    callback = PROGRESS_CALLBACK.get()
    if callback is not None and args and args[0] == "sophon":
        env["HOYODOWN_PROGRESS"] = "1"
        lines = deque(maxlen=1000)
        with subprocess.Popen([str(BIN), *args], stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                              stdin=subprocess.PIPE if stdin_data is not None else subprocess.DEVNULL,
                              text=True, bufsize=1, env=env) as proc:
            if stdin_data is not None:
                assert proc.stdin is not None
                proc.stdin.write(stdin_data)
                proc.stdin.close()
            assert proc.stdout is not None
            for line in proc.stdout:
                event = progress_event(line)
                if event is not None:
                    callback(event)
                else:
                    lines.append(line)
            proc.wait()
        out = "".join(lines)
        stdout = out
    else:
        proc = subprocess.run([str(BIN), *args], capture_output=True, text=True, input=stdin_data, env=env,
                              timeout=subprocess_timeout(args))
        out = proc.stdout + proc.stderr
        stdout = proc.stdout
    shown = redact(out)
    if secret:
        shown = shown.replace(secret, "<game-id>")
    log(f"$ hoyodown {redact(' '.join(args))}")
    if log_output and shown.strip():
        log(shown.strip())
    if proc.returncode != 0:
        raise RuntimeError(shown.strip() or f"exit {proc.returncode}")
    return stdout


def installed_version(cfg: Path) -> str:
    cp = configparser.ConfigParser()
    cp.optionxform = str
    with cfg.open(encoding="utf-8") as fh:
        cp.read_file(fh)
    return cp["General"]["game_version"].strip()


def game_id(code: str) -> str:
    data = json.loads(run_hoyo(["game", "--region", REGION, "--json"], log_output=False))
    GAME_IDS.update(str(g.get("id", "")) for g in data if g.get("id"))
    for entry in data:
        if entry.get("code") == code:
            return entry["id"]
    raise RuntimeError(f"game code {code} not found in region {REGION}")


def version_list(code: str) -> list[dict]:
    return json.loads(run_hoyo(["game", code, "--region", REGION, "--json"]))


def sophon_versions(versions: list[dict]) -> list[dict]:
    # The catalog may put a newer pre-download ahead of the released build.
    return [v for v in versions
            if v.get("protocol") == "sophon" and v.get("branch") == "main"]


def steps(current: str, versions: list[dict]) -> list[tuple[str, str]] | None:
    """BFS over official diff tags; fall back to direct tag-to-tag diff."""
    sv = sophon_versions(versions)
    if not sv:
        return None
    target = sv[0]["version"]
    if current == target:
        return []
    parents: dict[str, list[str]] = {v["version"]: v.get("update_from", []) for v in sv}
    q = deque([(current, [current])])
    seen = {current}
    while q:
        cur, path = q.popleft()
        for nxt, ps in parents.items():
            if cur in ps and nxt not in seen:
                npath = path + [nxt]
                if nxt == target:
                    return list(zip(npath, npath[1:]))
                seen.add(nxt)
                q.append((nxt, npath))
    # Patched HoyoDown sends tag= for both sides, so any available old tag works.
    return [(current, target)]


def cleanup_downloads(full_name: str | None = None, *, code: str | None = None, versions=()) -> None:
    """Remove only this task's scope; never clear shared legacy or other games."""
    dirs = []
    if code is not None:
        for version in versions:
            dirs.extend((cache_scope(code, version), UPDATE_TEMP / code / version / SOPHON_REGION))
    if full_name:
        dirs.append(FULL / full_name)
    for d in dirs:
        if d.exists():
            shutil.rmtree(d, ignore_errors=True)
        d.mkdir(parents=True, exist_ok=True)


def set_config_version(cfg: Path, version: str) -> None:
    if CFG.get("backupConfig", True):
        backup = cfg.with_suffix(cfg.suffix + ".bak")
        shutil.copy2(cfg, backup)
    text = cfg.read_text(encoding="utf-8")
    new, n = re.subn(r"(?m)^game_version=.*$", f"game_version={version}", text)
    if n != 1:
        raise RuntimeError(f"cannot update game_version in {cfg}")
    cfg.write_text(new, encoding="utf-8")
    log(f"updated {cfg.name}: {version}")


def sophon_cmd(action: str, gid: str, frm: str, to: str, out: Path, threads: int, silent: bool, dry: bool) -> list[str]:
    cmd = ["sophon", action, gid, "game"]
    if action == "update":
        cmd += [frm, to]
    else:
        cmd += [to]
    cmd += [str(out), "--region", SOPHON_REGION, "--threads", str(threads)]
    if silent:
        cmd.append("--silent")
    if dry:
        cmd.append("--dry-run")
    return cmd


def has_installation_paths(game: dict) -> bool:
    return all(isinstance(game.get(key), str) and bool(game[key].strip())
               for key in ("config", "dir"))


def resource_plan(game: dict, versions=None) -> dict:
    """Choose resource-only download independently of installation support."""
    versions = version_list(game["code"]) if versions is None else versions
    installed = has_installation_paths(game)
    if installed:
        if not Path(game["config"]).is_file() or not Path(game["dir"]).is_dir():
            raise RuntimeError("找不到安装目录或 config.ini，请先修正已有游戏路径")
        current = installed_version(Path(game["config"]))
    else:
        current = None
    branch = "predownload"
    candidates = [v for v in versions if v.get("protocol") == "sophon" and v.get("branch") == branch]
    if not candidates and not installed:
        branch = "main"
        candidates = sophon_versions(versions)
    if not candidates:
        raise RuntimeError("官方暂未开放预下载" if installed else "官方暂未提供可下载的资源清单")
    target = max(candidates, key=lambda v: tuple(int(p) for p in v["version"].split(".")))
    if current is not None:
        if tuple(map(int, current.split("."))) >= tuple(map(int, target["version"].split("."))):
            raise RuntimeError("本机已安装目标或更新版本，无需预下载")
        if current not in target.get("update_from", []):
            raise RuntimeError("请先更新正式版，再预下载下一版本")
    return dict(mode="incremental" if installed else "full", current=current,
                version=target["version"], branch=branch)


def resource_command(game: dict, plan: dict, threads: int, silent: bool, dry: bool) -> list[str]:
    if plan["mode"] == "full":
        cmd = sophon_cmd("full", game["code"], "", plan["version"], SPOOL, threads, silent, dry)
        cmd[3] = "all"
    else:
        cmd = sophon_cmd("update", game["code"], plan["current"], plan["version"], Path(game["dir"]), threads, silent, dry)
    return cmd + ["--branch", plan["branch"], "--cache-only"]


def predownload_game(game: dict, args: argparse.Namespace) -> str:
    code, name = game["code"], game["name"]
    if not has_installation_paths(game):
        plan = resource_plan(game)
        cmd = resource_command(game, plan, args.threads, args.silent, args.dry_run)
        output = run_hoyo(cmd, stdin_data=None, cache_code=code)
        status = "整包预下载预检通过（未下载）" if args.dry_run else "整包预下载完成"
        source = "官方预下载版" if plan["branch"] == "predownload" else "当前正式版"
        return (f"{name}: {plan['version']} {status}（{source}，本体及全部官方资源分类）\n"
                f"缓存目录: {cache_scope(code, plan['version']) / 'full'}；仅保存资源，不安装、不修改游戏版本号"
                + (f"\n{redact(output.strip())}" if output.strip() else ""))
    cfg, outdir = Path(game["config"]), Path(game["dir"])
    if not cfg.exists() or not outdir.is_dir():
        raise RuntimeError(f"{name}: 找不到安装目录或 config.ini（请改 games.json）")
    current = installed_version(cfg)
    versions = version_list(code)
    candidates = [v for v in versions
                  if v.get("protocol") == "sophon" and v.get("branch") == "predownload"]
    if not candidates:
        raise RuntimeError(f"{name}: 官方暂未开放预下载")
    target = candidates[0]
    latest = target["version"]
    if current == latest:
        raise RuntimeError(f"{name}: 本机已安装预下载目标版本 {latest}，无需预下载")
    if current not in target.get("update_from", []):
        raise RuntimeError(f"{name}: 预下载不支持从 {current} 增量获取 {latest}，请先更新正式版")
    gid = game_id(code)
    cmd = sophon_cmd("update", gid, current, latest, outdir,
                     args.threads, args.silent, args.dry_run)
    cmd += ["--branch", "predownload", "--cache-only"]
    output = run_hoyo(cmd, gid, stdin_data=None if args.dry_run else "y\n", cache_code=code)
    status = "预下载预检通过（未下载）" if args.dry_run else "预下载完成"
    detail = redact(output.strip())
    return (f"{name}: {current} -> {latest} {status}\n"
            f"缓存目录: {SPOOL}；未修改游戏文件或版本号"
            + (f"\n{detail}" if detail else ""))


def publish_full_tree(source: Path, destination: Path):
    """Copy a full update through directory handles, never destination symlinks."""
    directory_flags = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW

    def copy_entries(src, dst):
        for name in os.listdir(src):
            info = os.stat(name, dir_fd=src, follow_symlinks=False)
            if stat.S_ISDIR(info.st_mode):
                try:
                    os.mkdir(name, stat.S_IMODE(info.st_mode), dir_fd=dst)
                except FileExistsError:
                    pass
                child_src = os.open(name, directory_flags, dir_fd=src)
                try:
                    child_dst = os.open(name, directory_flags, dir_fd=dst)
                    try:
                        copy_entries(child_src, child_dst)
                    finally:
                        os.close(child_dst)
                finally:
                    os.close(child_src)
            elif stat.S_ISREG(info.st_mode):
                try:
                    target = os.stat(name, dir_fd=dst, follow_symlinks=False)
                except FileNotFoundError:
                    target = None
                if target is not None and not stat.S_ISREG(target.st_mode):
                    raise RuntimeError(f"整包更新目标不是普通文件: {name}")
                temporary = ".hoyo-update-" + uuid.uuid4().hex
                try:
                    with os.fdopen(os.open(name, os.O_RDONLY | os.O_NOFOLLOW, dir_fd=src), "rb") as reader:
                        with os.fdopen(os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL,
                                               0o600, dir_fd=dst), "wb") as writer:
                            shutil.copyfileobj(reader, writer)
                            writer.flush()
                            os.fchmod(writer.fileno(), stat.S_IMODE(info.st_mode))
                            os.utime(writer.fileno(), ns=(info.st_atime_ns, info.st_mtime_ns))
                    os.replace(temporary, name, src_dir_fd=dst, dst_dir_fd=dst)
                finally:
                    try:
                        os.unlink(temporary, dir_fd=dst)
                    except FileNotFoundError:
                        pass
            else:
                raise RuntimeError(f"整包资源不是普通文件或目录: {name}")

    src = os.open(source, directory_flags)
    try:
        dst = os.open(destination, directory_flags)
        try:
            copy_entries(src, dst)
        finally:
            os.close(dst)
    finally:
        os.close(src)


def process_game(game: dict, args: argparse.Namespace) -> str:
    code, name = game["code"], game["name"]
    if not has_installation_paths(game):
        return f"{name}: 跳过，未安装，请先在 games.json 配置安装路径"
    cfg = Path(game["config"])
    outdir = Path(game["dir"])
    if not cfg.exists() or not outdir.is_dir():
        return f"{name}: 跳过，找不到安装目录或 config.ini（请改 games.json）"

    current = installed_version(cfg)
    gid = game_id(code)
    versions = version_list(code)
    sv = sophon_versions(versions)
    latest = sv[0]["version"] if sv else "?"

    path = steps(current, versions)
    if path == []:
        return f"{name}: 已是最新 {current}"
    if path is None:
        return f"{name}: 没有可用的 Sophon 版本清单"

    if args.full and path == [(current, latest)]:
        tmpdir = FULL / f"{code}-{latest}-full"
        cmd = sophon_cmd("full", gid, "", latest, tmpdir, args.threads, args.silent, args.dry_run)
        run_hoyo(cmd, gid, stdin_data=None if args.dry_run else "y\n", cache_code=code)
        if args.dry_run:
            return f"{name}: 指定 --full，预检通过（DRY-RUN，未下载）"
        publish_full_tree(tmpdir, outdir)
        set_config_version(cfg, latest)
        cleanup_downloads(f"{code}-{latest}-full", code=code, versions=[latest])
        return f"{name}: 整包更新 {current} -> {latest} 完成"

    chain = " -> ".join([current] + [to for _, to in path])
    for frm, to in path:
        cmd = sophon_cmd("update", gid, frm, to, outdir, args.threads, args.silent, args.dry_run)
        run_hoyo(cmd, gid, stdin_data=None if args.dry_run else "y\n", cache_code=code)
    if not args.dry_run:
        set_config_version(cfg, path[-1][1])
        cleanup_downloads(code=code, versions=[to for _, to in path])
    suffix = "DRY-RUN" if args.dry_run else "完成"
    return f"{name}: {chain} {suffix}"


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--apply", action="store_true", help="真的下载并写入游戏目录；默认只 dry-run")
    ap.add_argument("--full", action="store_true", help="强制整包下载到 fullDir 再覆盖")
    ap.add_argument("--predownload", action="store_true", help="预下载未来版本分片到缓存，不覆盖游戏；默认仅预检，--apply 才下载")
    ap.add_argument("--game", help="只处理一个游戏 code，例如 bh3")
    ap.add_argument("--threads", type=int, default=int(CFG.get("threads", 4)))
    ap.add_argument("--silent", action="store_true")
    args = ap.parse_args()
    args.dry_run = not args.apply
    if args.predownload and args.full:
        ap.error("--predownload 不能与 --full 同用")

    if not BIN.exists():
        print(f"缺少 {BIN}，请先构建 HoyoDown", file=sys.stderr)
        return 1
    if not GAMES:
        print(f"没有游戏配置，请检查 {GAMES_FILE}", file=sys.stderr)
        return 1

    targets = [g for g in GAMES if not args.game or g["code"] == args.game]
    if args.game and not targets:
        print(f"games.json 里没有 code={args.game}", file=sys.stderr)
        return 1

    mode = "DRY-RUN（不写游戏目录）" if args.dry_run else (
        "预下载（只写分片缓存，不写游戏目录）" if args.predownload else "APPLY（会写入游戏目录）")
    print(f"模式: {mode}")
    print(f"游戏清单: {GAMES_FILE}")
    print(f"下载/分片目录: {FULL} / {SPOOL}")
    failed = False
    for game in targets:
        try:
            print(predownload_game(game, args) if args.predownload else process_game(game, args))
        except Exception as exc:
            print(f"{game['name']}: 失败 - {exc}")
            failed = True
    if args.dry_run:
        print("确认无误后加 --apply 执行。")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
