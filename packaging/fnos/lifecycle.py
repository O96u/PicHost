#!/usr/bin/env python3
"""fnOS configuration and guarded v2-only data removal. No shell-sourced settings."""
import fcntl
import json
import os
from pathlib import Path
import re
import shutil
import socket
import stat
import sys
import subprocess
import tempfile

APP = "pichost"
DEFAULT = "6892"


def port(value):
    if not re.fullmatch(r"[0-9]{1,5}", value) or not 1024 <= int(value) <= 65535:
        raise ValueError("端口必须为 1024–65535 的整数")
    return str(int(value))


def path_env(name):
    value = os.environ.get(name, "")
    if not value or not Path(value).is_absolute():
        raise ValueError(f"{name} 缺失或不是绝对路径")
    return Path(value)


def read_port(etc, default=DEFAULT):
    p = etc / "pichost.port"
    if p.is_symlink():
        raise ValueError("端口配置不是普通文件")
    if p.exists():
        if not p.is_file():
            raise ValueError("端口配置不是普通文件")
        return port(p.read_text(encoding="utf-8").strip())
    return port(default)


def atomic(path, data, mode=0o600):
    if path.is_symlink() or (path.exists() and not path.is_file()):
        raise ValueError(f"拒绝写入异常文件：{path.name}")
    fd, name = tempfile.mkstemp(prefix="." + path.name + ".", dir=path.parent)
    try:
        with os.fdopen(fd, "wb") as f:
            os.fchmod(f.fileno(), mode)
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        os.replace(name, path)
    finally:
        if os.path.exists(name):
            os.unlink(name)


def free_port(value):
    # Match the FPK's explicit IPv4 wildcard listener.
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            sock.bind(("0.0.0.0", int(value)))
        except OSError as exc:
            raise ValueError(f"端口 {value} 无法监听，请选择空闲端口") from exc


def ensure_stopped(var, target):
    pidfile = var / "pichost.pid"
    if pidfile.is_symlink():
        raise ValueError("PID 文件异常")
    if pidfile.exists():
        if not pidfile.is_file():
            raise ValueError("PID 文件异常")
        raw = pidfile.read_text().strip()
        if raw.isdecimal() and int(raw) > 1:
            try:
                os.kill(int(raw), 0)
            except ProcessLookupError:
                pass
            except PermissionError:
                raise ValueError("无法确认进程已停止") from None
            else:
                raise ValueError("请先停止 PicHost 再执行操作")
    expected = (target / "bin" / APP).resolve()
    for proc in Path("/proc").iterdir():
        if not proc.name.isdecimal():
            continue
        try:
            exe = os.readlink(proc / "exe").removesuffix(" (deleted)")
        except (FileNotFoundError, ProcessLookupError, PermissionError):
            continue
        if Path(exe) == expected:
            raise ValueError("PicHost 仍有运行进程，请先停止")


def configure(etc, var, target, action, selected, default=DEFAULT):
    current = read_port(etc, default)
    config = etc / "pichost.port"
    # Reinstall and upgrade preserve the retained v2 port. Only explicit
    # config can change an existing selection.
    value = current if action == "upgrade" or (action == "install" and config.exists()) else port(selected or current)
    ensure_stopped(var, target)
    if action != "upgrade":
        free_port(value)
    ui = target / "ui" / "config"
    if ui.is_symlink() or not ui.is_file():
        raise ValueError("桌面入口配置不存在或异常")
    original = ui.read_bytes()
    data = json.loads(original)
    data[".url"]["pichost.Application"]["port"] = value
    etc.mkdir(parents=True, exist_ok=True)
    mode = stat.S_IMODE(ui.stat().st_mode)
    atomic(ui, (json.dumps(data, ensure_ascii=False, indent=2) + "\n").encode(), mode)
    try:
        atomic(config, (value + "\n").encode())
    except Exception:
        atomic(ui, original, mode)
        raise
    print(f"PicHost 管理端口：{value}")


def legacy_source(var):
    candidates = []
    for folder in (var, var / "data"):
        database = folder / "pichost.db"
        if folder.is_symlink() and folder != var:
            raise ValueError("旧版数据目录不能为符号链接")
        if database.is_symlink():
            raise ValueError("旧版数据库不能为符号链接")
        if database.is_file():
            candidates.append(folder)
    if len(candidates) > 1:
        raise ValueError("发现多个旧版数据目录，请离线指定迁移来源")
    return candidates[0] if candidates else None


def data_directory(var):
    root = var / "data"
    canonical = root / "current"
    previous = var / "data-v2"
    for path in (root, canonical, previous):
        if path.is_symlink() or (path.exists() and not path.is_dir()):
            raise ValueError("应用数据目录异常")
    if previous.exists():
        if canonical.exists():
            raise ValueError("发现多个应用数据目录，请先检查，禁止覆盖")
        return previous
    return canonical


def migrate_old_installation(var, target):
    source = legacy_source(var)
    if source is None:
        return False
    data = data_directory(var)
    binary = str(target / "bin" / APP)
    ensure_stopped(var, target)
    data.parent.mkdir(parents=True, exist_ok=True)
    args = ["check-legacy-target", str(data)] if data.exists() else ["migrate-legacy", str(source), str(data)]
    result = subprocess.run([binary, *args], timeout=3600)
    if result.returncode:
        raise ValueError("旧版数据迁移失败或目标目录已存在；旧数据未删除，请检查日志并离线迁移")
    return True


def initialize_admin(var, target):
    data = data_directory(var)
    if data.is_symlink() or (data.exists() and not data.is_dir()):
        raise ValueError("应用数据目录异常")
    username = os.environ.get("wizard_admin_username", "").strip()
    password = os.environ.get("wizard_admin_password", "")
    confirm = os.environ.get("wizard_admin_password_confirm", "")
    # Existing databases are checked by the Go program itself. Never reset
    # an administrator during reinstall or an interrupted installation.
    if password != confirm:
        raise ValueError("两次输入的密码不一致")
    registration = os.environ.get("wizard_allow_registration", "no")
    if registration not in ("no", "yes"):
        raise ValueError("无效的用户注册设置")
    payload = json.dumps({"username": username, "password": password,
                          "allowRegistration": registration == "yes"}, ensure_ascii=False)
    env = {k: v for k, v in os.environ.items() if not k.startswith("wizard_")}
    result = subprocess.run([str(target / "bin" / APP), "init-admin", str(data)],
                            input=payload, text=True, env=env, stdout=subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL, timeout=120)
    if result.returncode:
        raise ValueError("管理员初始化失败，请检查账号、密码和应用目录权限；已有数据不会被覆盖")


def recovery_request():
    # New field names deliberately ignore stale v2.0.4 wizard selections.
    action = os.environ.get("wizard_recovery_operation", "none") or "none"
    if action not in ("none", "admin", "login", "domains"):
        raise ValueError("未知恢复操作")
    payload = ""
    if action == "admin":
        username = os.environ.get("wizard_recovery_target", "").strip()
        new_username = os.environ.get("wizard_recovery_rename", "").strip()
        password = os.environ.get("wizard_recovery_new_password", "")
        confirm = os.environ.get("wizard_recovery_repeat_password", "")
        if password != confirm or not 8 <= len(password.encode("utf-8")) <= 256:
            raise ValueError("新密码必须为 8–256 字节且两次输入一致")
        for name in (username, new_username):
            if name and not re.fullmatch(r"[a-zA-Z0-9_]{3,32}", name):
                raise ValueError("管理员账号必须为 3–32 位字母、数字或下划线")
        payload = json.dumps({"username": username, "newUsername": new_username,
                              "password": password}, ensure_ascii=False)
    return action, payload


def recovery_receipt(etc):
    p = etc / "pichost.recovery"
    if p.is_symlink() or (p.exists() and not p.is_file()):
        raise ValueError("恢复状态文件异常")
    if not p.exists():
        return None
    value = p.read_text(encoding="utf-8").strip()
    if value not in ("admin", "login", "domains"):
        raise ValueError("恢复状态文件无效")
    return value


def config_request(etc):
    # Check the action and receipt before validating password fields so a
    # persisted choice never triggers a second credential reset.
    action = os.environ.get("wizard_recovery_operation", "none") or "none"
    if action not in ("none", "admin", "login", "domains"):
        raise ValueError("未知恢复操作")
    if action != "none" and recovery_receipt(etc) == action:
        return action, None
    return recovery_request()


def stop_for_config(var, target):
    try:
        ensure_stopped(var, target)
        return
    except ValueError:
        pass
    # Some fnOS versions invoke the callback before stopping the application.
    # Use our own existing graceful stop hook, outside the lifecycle lock.
    env = {k: v for k, v in os.environ.items() if not k.startswith("wizard_")}
    result = subprocess.run([str(Path(__file__).with_name("main")), "stop"],
                            env=env, timeout=50)
    if result.returncode:
        raise ValueError("无法停止 PicHost；请手动停止应用后重试")
    ensure_stopped(var, target)


def recover_access(etc, var, target, action, payload):
    if action == "none":
        return False
    if recovery_receipt(etc) == action:
        print("已执行过相同恢复操作，本次不重复执行。")
        return True
    if payload is None:
        raise ValueError("恢复状态已改变，请重新打开配置")
    # The package hook runs as the app user with the app's private data paths.
    if os.environ.get("TRIM_APPNAME", APP) != APP:
        raise ValueError("应用包名不匹配")
    ensure_stopped(var, target)
    data = data_directory(var)
    db = data / "pichost-v2.db"
    if db.is_symlink() or not db.is_file():
        raise ValueError("未找到现有数据库，拒绝初始化或覆盖")
    env = {k: v for k, v in os.environ.items() if not k.startswith("wizard_")}
    commands = {"admin": "reset-admin", "login": "reset-login-verification", "domains": "clear-domains"}
    etc.mkdir(parents=True, exist_ok=True)
    receipt = etc / "pichost.recovery"
    previous = recovery_receipt(etc)
    # Reserve before invoking the command: a crash must never replay a reset.
    # A known nonzero exit restores the prior receipt so the user can retry.
    atomic(receipt, (action + "\n").encode())
    result = subprocess.run([str(target / "bin" / APP), commands[action], str(data)],
                            input=payload, text=True, env=env, stdout=subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL, timeout=120)
    if result.returncode:
        if previous is None:
            receipt.unlink()
        else:
            atomic(receipt, (previous + "\n").encode())
        raise ValueError(f"恢复操作 {action} 失败（退出码 {result.returncode}）；请检查数据库权限、管理员账号或用户名冲突")
    print("PicHost 恢复成功；原端口保留，请重新启动应用。")
    return True



def private_root(raw, app_root, kind, storage, allow_test=False):
    expected = app_root / kind
    actual = raw.resolve(strict=True)
    if not raw.is_absolute() or actual != expected.resolve(strict=True) or not actual.is_dir():
        raise ValueError("应用私有路径不匹配，拒绝清理")
    if actual != expected and not re.fullmatch(rf"/vol[0-9]+/{storage}/pichost", str(actual)):
        raise ValueError("不是飞牛应用私有目录，拒绝清理")
    if not allow_test and app_root != Path("/var/apps/pichost"):
        raise ValueError("应用根目录不匹配")
    return actual


def check_mounts(roots):
    lines = Path("/proc/self/mountinfo").read_text().splitlines()
    if not lines:
        raise ValueError("无法确认挂载信息")
    for line in lines:
        fields = line.split()
        if len(fields) < 6:
            raise ValueError("挂载信息异常")
        path = Path(re.sub(r"\\([0-7]{3})", lambda m: chr(int(m.group(1), 8)), fields[4]))
        if any(path == root or root in path.parents for root in roots):
            raise ValueError("数据目录内有独立挂载，拒绝删除")


def purge(var, etc, target, app_root=Path("/var/apps/pichost"), allow_test=False):
    var = private_root(var, app_root, "var", "@appdata", allow_test)
    etc = private_root(etc, app_root, "etc", "@appconf", allow_test)
    if target.resolve() != (app_root / "target").resolve(strict=True):
        raise ValueError("应用程序目录不匹配")
    if var == etc or var in etc.parents or etc in var.parents:
        raise ValueError("应用目录重叠")
    ensure_stopped(var, target)
    # Do not touch v1 files, unrelated shared directories, external backends
    # or downloaded backups. Delete only explicitly owned v2 paths.
    data = data_directory(var)
    files = (var / "pichost.log", *(var / f"pichost.log.{i}" for i in range(1, 4)),
             var / "pichost.pid", var / "pichost-config-error.log",
             etc / "pichost.port", etc / "pichost.recovery")
    if data.is_symlink() or (data.exists() and not data.is_dir()):
        raise ValueError("应用数据目录异常，拒绝删除")
    for p in files:
        if p.is_symlink() or (p.exists() and not p.is_file()):
            raise ValueError("私有文件异常，拒绝删除")
    # Do not delete a nested data directory on a separately mounted parent.
    roots = (data.parent, data, *files) if data.parent == var / "data" else (data, *files)
    check_mounts(roots)
    if not shutil.rmtree.avoids_symlink_attacks:
        raise ValueError("当前 Python 不支持安全目录删除")
    # Preflight predictable permission failures before destructive operations.
    if data.exists():
        for directory, subdirs, _ in os.walk(data, followlinks=False):
            if not os.access(directory, os.R_OK | os.W_OK | os.X_OK):
                raise ValueError("数据目录权限不足")
            subdirs[:] = [n for n in subdirs if not (Path(directory) / n).is_symlink()]
    for p in (var, etc, data.parent):
        if not p.exists():
            continue
        if not os.access(p, os.W_OK | os.X_OK):
            raise ValueError("应用目录权限不足")
    if data.exists():
        shutil.rmtree(data)
    for p in files:
        p.unlink(missing_ok=True)
    if data.exists() or any(p.exists() for p in files):
        raise ValueError("清理后仍有数据残留")
    print("PicHost 私有数据已删除；外部存储和历史数据未清理。")


def main():
    action = sys.argv[1]
    if action == "check-port":
        free_port(port(sys.argv[2]))
        return
    etc = path_env("TRIM_PKGETC")
    var = path_env("TRIM_PKGVAR")
    target = path_env("TRIM_APPDEST")
    default = os.environ.get("TRIM_SERVICE_PORT") or DEFAULT
    if action == "data-dir":
        print(data_directory(var))
        return
    if action == "port":
        print(read_port(etc, default))
        return
    if action == "upgrade-preflight":
        old = os.environ.get("TRIM_OLD_APPVER", "")
        if re.fullmatch(r"1\.[0-9]+\.[0-9]+", old):
            if legacy_source(var) is None:
                raise ValueError("未找到应用私有目录中的旧版数据库；旧 Docker 数据卷请先离线迁移，禁止空库覆盖升级")
            if data_directory(var).exists():
                raise ValueError("新版数据目录已存在，请先离线检查，禁止覆盖")
            ensure_stopped(var, target)
            return
        if not re.fullmatch(r"2\.[0-9]+\.[0-9]+(?:-[0-9]+|-(?:beta|rc)\.[0-9]+)?", old):
            raise ValueError("不支持的旧版本；请先备份并离线迁移")
        return
    if action == "uninstall":
        choice = os.environ.get("wizard_delete_data", "no")
        if choice not in ("no", "yes"):
            raise ValueError("未知卸载数据选项")
        if choice == "no":
            print("保留 PicHost 应用数据；系统自身目录保留行为需以实机为准")
            return
        if os.environ.get("TRIM_APPNAME") != APP:
            raise ValueError("应用包名不匹配")
    if action == "uninstall":
        # Validate private roots before even opening a lifecycle lock.
        var = private_root(var, Path("/var/apps/pichost"), "var", "@appdata")
        etc = private_root(etc, Path("/var/apps/pichost"), "etc", "@appconf")
    else:
        var.mkdir(parents=True, exist_ok=True)
    if action == "config":
        recovery_action, recovery_payload = config_request(etc)
        if recovery_action == "none":
            port(os.environ.get("wizard_admin_port") or read_port(etc, default))
        elif recovery_payload is not None:
            db = data_directory(var) / "pichost-v2.db"
            if db.is_symlink() or not db.is_file():
                raise ValueError("未找到现有数据库，拒绝恢复")
        stop_for_config(var, target)
    # Use the same persistent directory inode lock as cmd/main.
    lock = os.open(var, os.O_RDONLY | os.O_DIRECTORY)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        if action == "uninstall":
            purge(var, etc, target)
        elif action == "config" and recover_access(etc, var, target, recovery_action, recovery_payload):
            pass  # Recovery is deliberately separate from port changes.
        elif action in ("install", "config", "upgrade"):
            migrated = False
            if action in ("install", "upgrade"):
                migrated = migrate_old_installation(var, target)
            configure(etc, var, target, action, os.environ.get("wizard_admin_port", ""), default)
            if action == "config":
                (etc / "pichost.recovery").unlink(missing_ok=True)
            if action == "install" and not migrated:
                initialize_admin(var, target)
        else:
            raise ValueError("未知生命周期操作")
    finally:
        os.close(lock)


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        message = f"PicHost：{exc}"
        print(message, file=sys.stderr)
        if len(sys.argv) > 1 and sys.argv[1] == "config":
            try:
                var = path_env("TRIM_PKGVAR")
                if var.is_dir():
                    atomic(var / "pichost-config-error.log", (message[:2048] + "\n").encode())
            except (OSError, ValueError):
                pass
        log = os.environ.get("TRIM_TEMP_LOGFILE")
        if log:
            try:
                with open(log, "a", encoding="utf-8") as f:
                    f.write(message + "\n")
            except OSError:
                pass
        sys.exit(1)
