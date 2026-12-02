"""Confirmed, no-overlay first installs. Never calls the legacy --full updater."""
from __future__ import annotations

from contextlib import contextmanager
import ctypes
import errno
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile
import uuid

import update


class InstallError(ValueError):
    """User-facing failure with a stable category for typed bridge events."""

    def __init__(self, message, category="install_failed"):
        super().__init__(message)
        self.category = category


def install_support(code):
    """UI capability hint only; Go still validates exact version/content evidence."""
    supported = code in ("hk4e", "hyg") and update.REGION == "cn"
    return dict(available=supported, version=None,
                title="可预览首次安装" if supported else "暂不支持首次安装",
                reason=("支持星布谷地国服 1.0.0 的官方整包部署，复用预下载缓存；首次运行可能仍需游戏内更新，启动兼容性未实测。" if code == "hyg" else
                        "支持原神国服的已验证版本，选择目录后还会核对正式版本与空间。") if supported else
                       "此游戏的首次安装流程尚未接入，预下载完成也不会解锁安装；这不表示官方资源缺失或游戏必需文件缺失。")


def friendly_install_error(error, code=None):
    category = getattr(error, "category", "install_failed")
    detail = str(error)
    if category == "unsupported_complete_content" or "unsupported_complete_content" in detail:
        if code in ("hk4e", "hyg") and update.REGION == "cn":
            return "当前正式版本尚未接入安装支持，暂不能首次安装；预下载缓存将保留，请等待此版本的安装支持。"
        return "此游戏当前暂不支持首次安装，完整安装内容尚未验证。请先通过官方启动器安装，再选择已有安装目录。"
    if isinstance(error, OSError) and error.errno == errno.ENOSPC:
        return "磁盘空间不足，未确认安装完成。请释放空间后检查安装恢复状态。"
    if isinstance(error, InstallError) and re.search(r"[\u4e00-\u9fff]", detail) and not re.search(r"Traceback|unsupported_|runtime|recipe|metadata", detail):
        return detail
    return "暂时无法完成安装操作，未确认安装成功。请检查安装恢复状态；详细原因已保存到本地日志。"


def canonical(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()


def _walk(value):
    yield value
    if isinstance(value, dict):
        for item in value.values():
            yield from _walk(item)
    elif isinstance(value, list):
        for item in value:
            yield from _walk(item)


def digest(plan):
    return hashlib.sha256(canonical({k: v for k, v in plan.items() if k != "plan_digest"})).hexdigest()


@contextmanager
def directory(path):
    """Pin every ancestor without following a single symlink."""
    path = os.path.abspath(os.fspath(path))
    fd = os.open("/", os.O_RDONLY | os.O_DIRECTORY)
    try:
        for part in Path(path).parts[1:]:
            next_fd = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
            os.close(fd)
            fd = next_fd
        yield fd
    finally:
        os.close(fd)


def identity(st):
    return [st.st_dev, st.st_ino]


def owned_dir(parent_fd, name, journal, key, save):
    """Recover an empty private directory left before its identity was journaled."""
    try:
        os.mkdir(name, 0o700, dir_fd=parent_fd)
        os.fsync(parent_fd)
    except FileExistsError:
        pass
    st = os.stat(name, dir_fd=parent_fd, follow_symlinks=False)
    if not stat.S_ISDIR(st.st_mode):
        raise InstallError("暂存任务不是目录，拒绝复用")
    if st.st_uid != os.getuid() or st.st_mode & 0o077:
        raise InstallError("暂存任务所有权不匹配")
    handle = os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=parent_fd)
    try:
        if os.listdir(handle):
            raise InstallError("暂存目录内容不属于本次安装，拒绝复用")
    finally:
        os.close(handle)
    journal[key] = identity(st)
    save()


def tree_bytes(path):
    """Bytes currently stored under path, following no symlink."""
    total = 0
    try:
        entries = os.scandir(path)
    except (FileNotFoundError, NotADirectoryError):
        return 0
    with entries:
        for entry in entries:
            try:
                if entry.is_symlink():
                    continue
                if entry.is_dir(follow_symlinks=False):
                    total += tree_bytes(entry.path)
                elif entry.is_file(follow_symlinks=False):
                    st = entry.stat(follow_symlinks=False)
                    total += min(st.st_size, st.st_blocks * 512)
            except FileNotFoundError:
                continue
    return total


def staged_bytes(job_path, plan):
    """Credit allocated payload/spool only; scratch files are rebuilt on retry."""
    return (min(tree_bytes(Path(job_path) / "payload"), int(plan["installed_bytes"]))
            + min(tree_bytes(Path(job_path) / "spool"), int(plan.get("cache_bytes", plan["network_bytes"]))))


def atomic_json(fd, name, value):
    temporary = ".tmp-" + str(uuid.uuid4())
    out = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=fd)
    try:
        with os.fdopen(out, "wb") as stream:
            stream.write(canonical(value))
            stream.flush()
            os.fsync(stream.fileno())
        os.rename(temporary, name, src_dir_fd=fd, dst_dir_fd=fd)
        os.fsync(fd)
    finally:
        try:
            os.unlink(temporary, dir_fd=fd)
        except FileNotFoundError:
            pass


@contextmanager
def store():
    with directory(update.WORK) as work:
        try:
            os.mkdir("install-jobs", 0o700, dir_fd=work)
        except FileExistsError:
            pass
        fd = os.open("install-jobs", os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=work)
        try:
            st = os.fstat(fd)
            if st.st_uid != os.getuid() or st.st_mode & 0o077:
                raise InstallError("安装任务目录权限不安全")
            yield fd
        finally:
            os.close(fd)


def read_json(fd, name):
    source = os.open(name, os.O_RDONLY | os.O_NOFOLLOW, dir_fd=fd)
    with os.fdopen(source, "r", encoding="utf-8") as stream:
        st = os.fstat(stream.fileno())
        if not stat.S_ISREG(st.st_mode) or st.st_uid != os.getuid():
            raise InstallError("任务记录不安全")
        return json.load(stream)


@contextmanager
def lock(fd, name):
    handle = os.open(name, os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW, 0o600, dir_fd=fd)
    try:
        st = os.fstat(handle)
        if not stat.S_ISREG(st.st_mode) or st.st_uid != os.getuid() or st.st_nlink != 1:
            raise InstallError("锁文件不安全")
        fcntl.flock(handle, fcntl.LOCK_EX)
        yield
    finally:
        os.close(handle)


def registry_lock():
    return directory(Path(update.GAMES_FILE).parent)


def game_snapshot(code):
    games = update.load_json(Path(update.GAMES_FILE))
    matches = [g for g in games if g.get("code") == code]
    if len(matches) != 1:
        raise InstallError("游戏代码不存在或重复")
    game = matches[0]
    return {k: game.get(k) for k in ("code", "dir", "config")}


def run_content(action, request):
    env = {**os.environ, "HOYODOWN_PROGRESS": "1"}
    if action in ("fetch", "verify"):
        plan = request.get("plan", {})
        code, version = plan.get("code"), plan.get("version")
        if isinstance(code,str) and isinstance(version,str):
            env.update(HOYODOWN_INSTALL_CACHE_ROOT=str(update.cache_scope(code,version) / "full"),
                       HOYODOWN_LEGACY_SPOOL_DIR=str(update.SPOOL))
    with tempfile.TemporaryFile(mode="w+t") as errors:
        process = subprocess.Popen([str(update.BIN), "install", action, "--json"],
                                   stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=errors,
                                   text=True, env=env)
        process.stdin.write(json.dumps(request))
        process.stdin.close()
        terminal = []
        expected = {"plan": "install_content", "fetch": "install_fetched", "verify": "install_verified"}[action]
        malformed = False
        for line in process.stdout:
            try:
                event = json.loads(line)
            except ValueError:
                malformed = True
                continue
            if event.get("type") == "progress":
                callback = update.PROGRESS_CALLBACK.get()
                if callback:
                    callback(event)
            else:
                terminal.append(event)
        process.stdout.close()
        process.wait()
        errors.seek(0)
        error_text = errors.read()[-1000:]
    if malformed or process.returncode or len(terminal) != 1 or terminal[0].get("type") != expected:
        reason = (terminal[0].get("user_message") or terminal[0].get("message")) if terminal else ""
        reason = reason or update.redact(error_text) or "下载器未返回有效完成凭据"
        category = "unsupported_complete_content" if "unsupported_complete_content" in reason else "install_failed"
        update.log("首次安装后端诊断: " + update.redact(reason))
        error = InstallError(reason, category)
        raise InstallError(friendly_install_error(error, request.get("code")), category)
    event = terminal[0]
    if action != "plan" and event.get("plan_digest") != request["plan_digest"]:
        raise InstallError("下载器凭据与确认计划不一致")
    if action == "verify":
        if (event.get("verified") is not True or event.get("inventory_oracle_version") != 1
                or not isinstance(event.get("inventory_digest"), str)
                or not re.fullmatch(r"[0-9a-f]{64}", event["inventory_digest"])
                or not isinstance(event.get("file_count"), int) or event["file_count"] < 1
                or not isinstance(event.get("verified_bytes"), int) or event["verified_bytes"] < 0):
            raise InstallError("完整清单验证未通过或凭据不完整")
    return event.get("content", event) if action == "plan" else event


def capacity(parent_fd, content, reusable_bytes=0):
    # All first-install bytes deliberately colocated: target-local private spool and scratch.
    fs = os.fstatvfs(parent_fd)
    block = fs.f_frsize or fs.f_bsize
    installed = int(content["installed_bytes"])
    cache = int(content.get("cache_bytes", content["network_bytes"]))
    assets = content.get("assets", []) + content.get("generated_artifacts", [])
    paths = [str(asset.get("path", "")) for asset in assets]
    parents = {str(parent) for path in paths for parent in Path(path).parents if str(parent) != "."}
    chunks = {chunk.get("url", "") for asset in content.get("assets", []) for chunk in asset.get("chunks", [])}
    allocation_overhead = (len(paths) * 2 + len(parents) + len(chunks) * 2 + 16) * block
    peak = max(int(content.get("peak_bytes", 0)), installed * 2 + cache) + allocation_overhead + 16 * 1024 * 1024
    # A retry already owns payload/spool bytes on disk; charging the full first-install
    # peak again would reject a resume that only needs to verify and rename.
    reusable = max(int(reusable_bytes), 0)
    required = max(peak - min(reusable, peak), allocation_overhead + 16 * 1024 * 1024)
    required = ((required + block - 1) // block) * block
    available = fs.f_bavail * block
    if available < required:
        raise InstallError("目标文件系统可用空间不足（包含缓存、暂存及安全余量）", "insufficient_space")
    return [{"device": os.fstat(parent_fd).st_dev, "network_bytes": int(content["network_bytes"]),
             "installed_bytes": installed, "cache_bytes": cache, "additional_peak_bytes": required,
             "reusable_bytes": reusable, "available_bytes": available}]


def preview_install(code, target):
    if not isinstance(target, str) or not target.strip():
        raise InstallError("请选择新的或空的安装目录", "invalid_target")
    absolute = os.path.abspath(os.path.expanduser(target))
    parent, leaf = os.path.split(absolute)
    if leaf in ("", ".", "..") or absolute == "/":
        raise InstallError("目标目录无效", "invalid_target")
    with directory(parent) as fd:
        initial = None
        try:
            st = os.stat(leaf, dir_fd=fd, follow_symlinks=False)
            if not stat.S_ISDIR(st.st_mode):
                raise InstallError("目标不是目录或是符号链接", "invalid_target")
            child = os.open(leaf, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
            try:
                if os.listdir(child):
                    raise InstallError("目标目录必须为空；已有游戏请使用配置路径", "invalid_target")
                if os.fstat(child).st_dev != os.fstat(fd).st_dev:
                    raise InstallError("目标目录不能是挂载点", "invalid_target")
                initial = identity(os.fstat(child))
            finally:
                os.close(child)
        except FileNotFoundError:
            pass
        content = run_content("plan", {"schema_version": 1, "code": code,
                                      "region": update.REGION, "branch": "main"})
        if content.get("type") == "install_content":
            content = {k: v for k, v in content.items() if k != "type"}
        if content.get("code") != code or content.get("region") != update.REGION:
            raise InstallError("官方内容身份与所选游戏/区域不一致")
        plan = dict(content)
        plan.update(schema_version=1, plan_id=str(uuid.uuid4()), code=code,
                    target={"absolute": absolute, "parent": parent, "leaf": leaf,
                            "parent_identity": identity(os.fstat(fd)), "initial_identity": initial},
                    registration_snapshot=game_snapshot(code), space_by_fs=capacity(fd, content))
        plan["plan_digest"] = digest(plan)
        # Content identity and recipe are immutable; reject float/noncanonical or unbounded local inputs.
        if any(isinstance(v, float) for v in _walk(plan)):
            raise InstallError("计划包含非整数容量或不确定数据")
    with store() as fd:
        atomic_json(fd, plan["plan_id"] + ".json", {"plan": plan, "journal": {"state": "planned"}})
    return view(plan, {"state": "planned"}, "install_plan")


def view(plan, journal, kind="install_state", error=None):
    state = journal["state"]
    retry = {"planned": "download", "downloading": "download", "verifying": "verify",
             "verified": "publish", "publishing": "publish", "published_unregistered": "register",
             "registered": "none"}.get(state, "repreview")
    return dict(type=kind, code=plan["code"], plan_id=plan["plan_id"], plan_digest=plan["plan_digest"],
                version=plan["version"], target=plan["target"]["absolute"], categories=plan.get("categories", []),
                space_by_fs=plan["space_by_fs"], state=state, retry_action=retry,
                ok=state == "registered" and not error, error_code="install_failed" if error else None,
                user_message=friendly_install_error(error, plan["code"]) if error else {"planned": "请确认完整内容和磁盘空间后安装",
                    "published_unregistered": "已发布，尚未登记；重试不会重新下载",
                    "registered": "安装并登记完成"}.get(state, "安装中断，可重试"))


def load_record(fd, code, plan_id, expected):
    try:
        if str(uuid.UUID(plan_id)) != plan_id:
            raise ValueError()
    except ValueError as exc:
        raise InstallError("任务标识无效") from exc
    record = read_json(fd, plan_id + ".json")
    plan = record["plan"]
    if plan["code"] != code or plan["plan_id"] != plan_id or plan["plan_digest"] != expected or digest(plan) != expected:
        raise InstallError("确认计划已改变，请重新预览")
    return record


def rename_noreplace(fd, source, target):
    libc = ctypes.CDLL(None, use_errno=True)
    rename = getattr(libc, "renameat2", None)
    if rename is None:
        raise InstallError("系统缺少安全的不覆盖发布能力")
    rename.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int, ctypes.c_char_p, ctypes.c_uint]
    rename.restype = ctypes.c_int
    if rename(fd, os.fsencode(source), fd, os.fsencode(target), 1):
        number = ctypes.get_errno()
        raise OSError(number, os.strerror(number))
    os.fsync(fd)


def fsync_tree(path):
    with directory(path) as fd:
        for entry in os.listdir(fd):
            st = os.stat(entry, dir_fd=fd, follow_symlinks=False)
            if stat.S_ISDIR(st.st_mode):
                fsync_tree(Path(path) / entry)
            elif stat.S_ISREG(st.st_mode):
                file = os.open(entry, os.O_RDONLY | os.O_NOFOLLOW, dir_fd=fd)
                try:
                    os.fsync(file)
                finally:
                    os.close(file)
            else:
                raise InstallError("暂存目录包含非普通文件")
        os.fsync(fd)


def register(plan):
    file = Path(update.GAMES_FILE)
    with registry_lock() as fd, lock(fd, file.name + ".lock"):
        games = read_json(fd, file.name)
        matches = [g for g in games if g.get("code") == plan["code"]]
        if len(matches) != 1:
            raise InstallError("登记游戏代码不存在或重复")
        game = matches[0]
        desired = {"code": plan["code"], "dir": plan["target"]["absolute"],
                   "config": str(Path(plan["target"]["absolute"]) / "config.ini")}
        current = {key: game.get(key) for key in desired}
        if current != desired and current != plan["registration_snapshot"]:
            raise InstallError("游戏登记已被修改，拒绝覆盖；请重新预览")
        game.update(desired)
        atomic_json(fd, file.name, games)


def apply_install(code, plan_id, expected):
    with store() as records:
        record = load_record(records, code, plan_id, expected)
        plan, journal = record["plan"], record["journal"]
        target = plan["target"]
        def save(state=None):
            if state:
                journal["state"] = state
            atomic_json(records, plan_id + ".json", record)
        try:
            with directory(target["parent"]) as parent:
                if identity(os.fstat(parent)) != target["parent_identity"]:
                    raise InstallError("目标父目录已改变")
                lock_name = ".hoyo-install-lock-" + hashlib.sha256(os.fsencode(target["leaf"])).hexdigest()
                with lock(parent, lock_name):
                    # Reload after target lock, as another cooperating process may have completed it.
                    record = load_record(records, code, plan_id, expected)
                    plan, journal = record["plan"], record["journal"]
                    job_name = ".hoyo-install-" + plan_id
                    if "job_identity" not in journal:
                        owned_dir(parent, job_name, journal, "job_identity", save)
                    job_path = Path(target["parent"]) / job_name
                    with directory(job_path) as job:
                        st = os.fstat(job)
                        if identity(st) != journal["job_identity"] or st.st_uid != os.getuid() or st.st_mode & 0o077:
                            raise InstallError("暂存任务所有权不匹配")
                        if "payload_identity" not in journal:
                            owned_dir(job, "payload", journal, "payload_identity", save)
                        def target_identity():
                            try:
                                return identity(os.stat(target["leaf"], dir_fd=parent, follow_symlinks=False))
                            except FileNotFoundError:
                                return None
                        payload_exists = False
                        try:
                            payload_exists = identity(os.stat("payload", dir_fd=job, follow_symlinks=False)) == journal["payload_identity"]
                        except FileNotFoundError:
                            pass
                        published = target_identity() == journal["payload_identity"]
                        if published and payload_exists:
                            raise InstallError("发布状态含糊，拒绝修改")
                        if published:
                            save("published_unregistered")
                        elif journal["state"] in ("published_unregistered", "registered") or not payload_exists:
                            raise InstallError("发布目录所有权不匹配，拒绝覆盖")
                        payload = Path(target["absolute"]) if published else job_path / "payload"
                        request = {"schema_version": 1, "plan": plan, "plan_digest": expected,
                                   "payload_root": str(payload), "scratch_root": str(job_path / "scratch"),
                                   "spool_root": str(job_path / "spool")}
                        receipt = None
                        if not published:
                            current = target_identity()
                            allowed = target["initial_identity"]
                            if current != allowed and not ((journal.get("empty_removed") or journal.get("empty_removal_intent")) and current is None):
                                raise InstallError("目标目录已改变，拒绝覆盖")
                            # A crash may leave a complete payload before the verified journal.
                            if journal["state"] in ("downloading", "verifying"):
                                try:
                                    receipt = run_content("verify", request)
                                except InstallError:
                                    pass
                            needs_fetch = receipt is None and journal["state"] in ("planned", "downloading", "verifying")
                            if needs_fetch:
                                capacity(parent, plan, reusable_bytes=staged_bytes(job_path, plan))
                            for child in ("scratch", "spool"):
                                try:
                                    os.mkdir(child, 0o700, dir_fd=job)
                                except FileExistsError:
                                    pass
                            if needs_fetch:
                                save("downloading")
                                run_content("fetch", request)
                                save("verifying")
                        if receipt is None:
                            receipt = run_content("verify", request)
                        journal["receipt"] = receipt
                        if not published:
                            save("verified")
                            fsync_tree(payload)
                            # Durable intent includes payload inode, allowing rename/journal crash reconciliation.
                            save("publishing")
                            if target["initial_identity"] and journal.get("empty_removal_intent") and target_identity() is None:
                                journal["empty_removed"] = True
                                save()
                            if target["initial_identity"] and not journal.get("empty_removed"):
                                if target_identity() != target["initial_identity"]:
                                    raise InstallError("原空目录身份已改变")
                                # Record removal intent first; a crash with original inode still present is safe to retry.
                                journal["empty_removal_intent"] = True
                                save()
                                os.rmdir(target["leaf"], dir_fd=parent)
                                journal["empty_removed"] = True
                                save()
                            rename_noreplace(parent, job_name + "/payload", target["leaf"])
                            save("published_unregistered")
                        if target_identity() != journal["payload_identity"]:
                            raise InstallError("发布目录在登记前已改变，拒绝登记")
                        register(plan)
                        save("registered")
            return view(plan, journal, "install_result")
        except Exception as exc:
            # A rename may have succeeded before fsync/journal failure; next retry reconciles inode.
            return view(plan, journal, "install_result", update.redact(str(exc)))


def retry_install(code, plan_id, expected):
    return apply_install(code, plan_id, expected)


def install_status(code):
    with store() as fd:
        candidates = []
        for name in os.listdir(fd):
            if re.fullmatch(r"[0-9a-f-]{36}\.json", name):
                record = read_json(fd, name)
                plan = record["plan"]
                if plan.get("code") == code:
                    record = load_record(fd, code, plan["plan_id"], plan["plan_digest"])
                    candidates.append(record)
        if not candidates:
            return dict(type="install_state", code=code, state="none", ok=False, retry_action="none",
                        user_message="尚无安装任务")
        # Keep active/failed jobs visible ahead of historical successful jobs.
        candidates.sort(key=lambda r: (r["journal"]["state"] != "registered", os.stat(r["plan"]["plan_id"] + ".json", dir_fd=fd).st_mtime_ns))
        record = candidates[-1]
        plan, journal = record["plan"], record["journal"]
        try:
            with directory(plan["target"]["parent"]) as parent:
                if identity(os.fstat(parent)) != plan["target"]["parent_identity"]:
                    raise InstallError("目标父目录已改变")
                if journal["state"] in ("published_unregistered", "registered"):
                    st = os.stat(plan["target"]["leaf"], dir_fd=parent, follow_symlinks=False)
                    if identity(st) != journal.get("payload_identity") or not stat.S_ISDIR(st.st_mode):
                        raise InstallError("发布目录身份已改变")
                    run_content("verify", {"schema_version": 1, "plan": plan, "plan_digest": plan["plan_digest"],
                                "payload_root": plan["target"]["absolute"],
                                "scratch_root": "", "spool_root": ""})
                    if journal["state"] == "registered":
                        snapshot = game_snapshot(code)
                        if snapshot["dir"] != plan["target"]["absolute"] or snapshot["config"] != str(Path(plan["target"]["absolute"]) / "config.ini"):
                            raise InstallError("登记路径已改变")
            return view(plan, journal)
        except Exception as exc:
            result = view(plan, journal, error=update.redact(str(exc)))
            result.update(state="inconsistent", retry_action="repreview")
            return result
