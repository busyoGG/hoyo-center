#!/usr/bin/env python3
"""JSON Lines adapter for the updater (status and final results only)."""
from __future__ import annotations

import argparse
import configparser
from contextlib import redirect_stdout
import json
import os
from pathlib import Path
import re
import sys
import tempfile

import update
import first_install


MISSING_PATHS = "跳过，找不到安装目录或 config.ini（请改 games.json）"
NO_VERSIONS = "没有可用的 Sophon 版本清单"


def emit(event: dict, stream=None) -> None:
    print(json.dumps(event, ensure_ascii=False), file=stream, flush=True)

def predownload_cached(game: dict, current: str, target: str) -> bool | None:
    """Check the exact target's cache; Go may pack local chunks, never download payloads."""
    try:
        gid = game["code"]  # --cache-status resolves existing regional aliases locally.
        if current is None:
            plan = update.resource_plan(game)
            if plan["version"] != target:
                return None
            command = update.resource_command(game, plan, 1, True, True) + ["--cache-status"]
        else:
            command = update.sophon_cmd("update", gid, current, target, Path(game["dir"]), 1, True, True)
            command += ["--branch", "predownload", "--cache-status"]
        output = update.run_hoyo(command, gid, log_output=False, cache_code=game["code"])
        for line in output.splitlines():
            try:
                event = json.loads(line)
            except ValueError:
                continue
            if isinstance(event, dict) and event.get("type") == "cache_status":
                value = event.get("complete")
                return value if isinstance(value, bool) else None
    except Exception as exc:
        # Unknown/cache check failures must not become a false completion badge.
        update.log("预下载缓存状态暂不可确认: " + update.redact(str(exc)))
    return None


def availability(game: dict, check_cache: bool = True) -> dict:
    if not update.has_installation_paths(game):
        try:
            plan = update.resource_plan(game)
        except RuntimeError:
            return dict(type="availability", release=dict(available=False,version=None,title="未安装",reason="安装游戏后可检查正式更新。"),
                        predownload=dict(available=False,version=None,title="暂无可下载资源",reason="官方暂未提供可下载的资源清单。"))
        cached = predownload_cached(game, None, plan["version"]) if check_cache else False
        source = "官方预下载版" if plan["branch"] == "predownload" else "当前正式版，非下一版本预下载"
        support = first_install.install_support(game["code"])
        install_hint = ("下载完成后可在下方选择安装位置，安装时复用已校验缓存。" if support["available"] else
                        "注意：本工具暂不能安装此游戏，下载完成也不会解锁安装；首次安装流程尚未接入，并非已确认缺少游戏必需文件。")
        return dict(type="availability", release=dict(available=False,version=None,title="未安装",reason="安装游戏后可检查正式更新。"),
                    predownload=dict(available=cached is not True,version=plan["version"],title="已下载" if cached is True else "可整包预下载",
                                     reason=f"{source}；游戏本体及全部官方资源分类，仅缓存，不安装、不写版本号。{install_hint}"))
    current = update.installed_version(Path(game["config"]))
    if not Path(game["dir"]).is_dir():
        raise RuntimeError("找不到安装目录")
    versions = update.version_list(game["code"])
    released = update.sophon_versions(versions)
    upcoming = [v for v in versions if v.get("protocol") == "sophon" and v.get("branch") == "predownload"]
    def state(builds: list[dict], pre: bool) -> dict:
        if not builds:
            return dict(available=False, version=None, title="暂未开放" if pre else "暂无可用版本",
                        reason="官方尚未开放下一版本的预下载。" if pre else "暂未获取到正式版本信息，请稍后重试。")
        target = builds[0]["version"]
        def version_key(value: str) -> tuple[int, ...]:
            return tuple(int(part) for part in value.split("."))
        if version_key(current) >= version_key(target):
            return dict(available=False, version=target, title="已下载" if pre else "已下载 · 已是最新",
                        reason="当前已安装此版本或更新版本。" if pre else "当前游戏无需更新，可以直接游玩。")
        if pre and current not in builds[0].get("update_from", []):
            return dict(available=False, version=target, title="请先更新游戏", reason="安装最新正式版后，才能预下载下一版本。")
        if pre and check_cache and predownload_cached(game, current, target):
            return dict(available=False, version=target, title="已下载",
                        reason="该版本所需资源已完整缓存并校验，正式开放后可用于更新安装。")
        return dict(available=True, version=target, title="可预下载" if pre else "发现新版本",
                    reason="现在提前下载，版本开放后再安装；不会影响当前游戏。" if pre else "下载并安装正式更新，完成后即可体验新版本。")
    return dict(type="availability", release=state(released, False), predownload=state(upcoming, True))


def stream_availability(game: dict) -> None:
    """Publish the catalog immediately, then refine just the cache badge."""
    result = availability(game, check_cache=False)
    pre = result["predownload"]
    if not pre["available"]:
        emit(result)
        return
    pending = dict(result, predownload=dict(pre, available=False,
                   title="可预下载 · 核对缓存中",
                   reason=pre["reason"] + " 正在核对缓存；大量旧分片会自动打包，首次整理需读取现有资源，不下载游戏文件。"), cache_pending=True)
    emit(pending)
    current = update.installed_version(Path(game["config"])) if update.has_installation_paths(game) else None
    cached = predownload_cached(game, current, pre["version"])
    if cached is True:
        result["predownload"] = dict(pre, available=False, title="已下载",
            reason=pre["reason"] + " 资源已缓存并校验，不代表已完成安装。")
    elif cached is None:
        result["predownload"] = dict(pre, title="可预下载 · 缓存待确认",
            reason=pre["reason"] + " 本地资源核对未完成，可重试检查或补齐缺失资源。")
    emit(result)


def friendly_error(error: str) -> str:
    if "未安装" in error:
        return "未安装，请先安装游戏并配置安装路径。"
    if "暂未开放预下载" in error:
        return "官方暂未开放预下载，请稍后再来。"
    if "请先更新正式版" in error:
        return "请先完成正式更新，再预下载下一版本。"
    if "找不到" in error or "No such file" in error:
        return "未找到游戏安装文件，请检查安装位置。"
    if "无需预下载" in error:
        return "当前已安装目标版本，无需预下载。"
    return "暂时无法完成操作，请检查网络后重试。详细原因已保存到本地日志。"


class GamePathError(ValueError):
    """A local configuration failure that can be shown directly to the user."""


def _save_game_path_locked(code: str, directory: str) -> dict:
    """Validate the exact selected directory and atomically save its paths."""
    if not isinstance(directory, str) or not directory.strip():
        raise GamePathError("请选择包含 config.ini 的游戏安装目录。")
    selected = Path(directory).expanduser().resolve()
    if not selected.is_dir():
        raise GamePathError("找不到所选安装目录，请重新选择包含 config.ini 的目录。")
    config = selected / "config.ini"
    if not config.is_file():
        raise GamePathError("所选目录中找不到 config.ini，请选择游戏实际安装目录。")
    try:
        parser = configparser.ConfigParser(interpolation=None)
        parser.optionxform = str
        with config.open(encoding="utf-8-sig") as stream:
            parser.read_file(stream)
        version = parser["General"]["game_version"].strip()
        if not re.fullmatch(r"[0-9]+(?:\.[0-9]+)+", version):
            raise ValueError("invalid game_version")
    except (OSError, UnicodeError, configparser.Error, KeyError, ValueError) as exc:
        raise GamePathError("config.ini 无效：需要 [General] 中的数字版本号 game_version（例如 1.2.3）。") from exc

    games_file = Path(update.GAMES_FILE)
    temporary = None
    try:
        # Other entries may have changed since update.GAMES was imported.
        games = update.load_json(games_file)
        if not isinstance(games, list) or any(not isinstance(game, dict) for game in games):
            raise GamePathError("游戏列表格式无效，未修改安装路径。")
        matches = [game for game in games if game.get("code") == code]
        if len(matches) != 1 or "name" not in matches[0]:
            raise GamePathError("游戏代码不存在或重复，未修改安装路径。")
        game = matches[0]
        game.update(dir=str(selected), config=str(config))
        entry = {key: game[key] for key in ("code", "name", "dir", "config")}
        entry.update(version=version, error=None, install_support=first_install.install_support(code))
        with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=games_file.parent,
                                         prefix=f".{games_file.name}.", suffix=".tmp", delete=False) as stream:
            temporary = Path(stream.name)
            json.dump(games, stream, ensure_ascii=False, indent=2)
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temporary, games_file)
        with first_install.directory(games_file.parent) as parent_fd:
            os.fsync(parent_fd)
        return entry
    except (OSError, UnicodeError, ValueError) as exc:
        if isinstance(exc, GamePathError):
            raise
        raise GamePathError("无法保存安装路径，请检查游戏列表文件和目录的读写权限后重试。") from exc
    finally:
        if temporary is not None:
            temporary.unlink(missing_ok=True)


def save_game_path(code: str, directory: str) -> dict:
    games_file = Path(update.GAMES_FILE)
    with first_install.directory(games_file.parent) as fd, first_install.lock(fd, games_file.name + ".lock"):
        return _save_game_path_locked(code, directory)


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    try:
        if argv and argv[0].startswith("install-"):
            action = argv[0]
            try:
                token = update.PROGRESS_CALLBACK.set(lambda event: emit(event))
                try:
                    if action == "install-preview" and len(argv) == 3:
                        result = first_install.preview_install(argv[1], argv[2])
                    elif action == "install-status" and len(argv) == 2:
                        result = first_install.install_status(argv[1])
                    elif action in ("install-apply", "install-retry") and len(argv) == 4:
                        handler = first_install.apply_install if action == "install-apply" else first_install.retry_install
                        result = handler(argv[1], argv[2], argv[3])
                    else:
                        raise first_install.InstallError("安装命令参数无效")
                finally:
                    update.PROGRESS_CALLBACK.reset(token)
                emit(result)
                return 0 if action in ("install-preview", "install-status") or result.get("ok") else 1
            except Exception as exc:
                update.log("首次安装操作失败: " + update.redact(str(exc)))
                emit(dict(type="install_unavailable" if action == "install-preview" else
                               "install_state" if action == "install-status" else "install_result",
                          code=argv[1] if len(argv) > 1 else "", ok=False, state="error",
                          plan_id=argv[2] if len(argv) == 4 else None,
                          plan_digest=argv[3] if len(argv) == 4 else None,
                          error_code=getattr(exc, "category", "install_failed"),
                          retry_action="repreview", user_message=first_install.friendly_install_error(exc, argv[1] if len(argv) > 1 else None)))
                return 1
        if argv and argv[0] == "set-path":
            if len(argv) != 3:
                raise GamePathError("请选择游戏和包含 config.ini 的安装目录。")
            entry = save_game_path(argv[1], argv[2])
            emit({"type": "configured", "games": [entry], "user_message": "安装路径已保存，可以检查更新了。"})
            return 0

        if argv == ["list"]:
            games = []
            for game in update.GAMES:
                entry = {key: game[key] for key in ("code", "name", "dir", "config")}
                entry.update(version=None, error=None, install_support=first_install.install_support(game["code"]))
                if not update.has_installation_paths(game):
                    entry["error"] = "未安装，请先配置安装路径。"
                    games.append(entry)
                    continue
                try:
                    with redirect_stdout(sys.stderr):
                        entry["version"] = update.installed_version(Path(game["config"]))
                except Exception as exc:
                    entry["error"] = update.redact(str(exc))
                games.append(entry)
            emit({"type": "games", "games": games,
                  "threads": int(update.CFG.get("threads", 4))})
            return 0

        if len(argv) != 2 or argv[0] not in ("check", "apply", "precheck", "predownload", "availability"):
            raise ValueError("Usage: gui_bridge.py list | check CODE | apply CODE | precheck CODE | predownload CODE")
        action, code = argv
        emit({"type": "status", "message": update.redact(f"Starting {action}: {code}")})
        matches = [game for game in update.GAMES if game["code"] == code]
        if len(matches) != 1:
            raise ValueError(f"Expected exactly one game with code={code}; found {len(matches)}")
        if not update.has_installation_paths(matches[0]) and action in ("check", "apply"):
            raise RuntimeError("未安装，请先安装或选择已有安装目录；可单独整包预下载资源。")
        if action == "availability":
            stream_availability(matches[0])
            return 0
        args = argparse.Namespace(full=False, threads=int(update.CFG.get("threads", 4)),
                                  silent=True, dry_run=(action in ("check", "precheck")))
        output_stream = sys.stdout
        if action in ("precheck", "predownload") and not update.has_installation_paths(matches[0]) and not first_install.install_support(code)["available"]:
            install_warning = " 注意：本工具暂不能安装此游戏；仅下载不会解除安装限制。"
        else:
            install_warning = ""
        token = update.PROGRESS_CALLBACK.set(lambda event: emit(event, output_stream))
        try:
            with redirect_stdout(sys.stderr):
                handler = update.predownload_game if action in ("precheck", "predownload") else update.process_game
                message = handler(matches[0], args)
        finally:
            update.PROGRESS_CALLBACK.reset(token)
        ok = not message.endswith((MISSING_PATHS, NO_VERSIONS))
        user_message = {
            "check": "更新准备已完成，请确认是否下载并安装。",
            "precheck": "预下载准备已完成，请确认是否下载到缓存。" + install_warning,
            "apply": "游戏更新完成，可以开始游玩了。",
            "predownload": "资源已下载到缓存，未安装、未修改游戏版本。请另行完成安装或正式更新。" + install_warning,
        }[action] if ok else friendly_error(message)
        emit({"type": "result", "ok": ok, "message": update.redact(message), "user_message": user_message})
        return 0 if ok else 1
    except Exception as exc:
        detail = update.redact(str(exc))
        update.log(detail)
        emit({"type": "result", "ok": False, "message": detail,
              "user_message": detail if isinstance(exc, GamePathError) else friendly_error(detail)})
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
