"""本机人工登记和凭据轮换。"""

import re
import uuid
from contextlib import suppress
from contextvars import ContextVar

from jumpserver_agent.ssh import write_json

from . import credentials, inventory

current_task = ContextVar("current_task", default="")


def _prompt(label, secret=False):
    import win32event

    mutex = win32event.CreateMutex(None, False, r"Local\JumpServerAgent.Dialog")
    try:
        if win32event.WaitForSingleObject(mutex, 120000) == win32event.WAIT_TIMEOUT:
            raise EOFError("等待认证弹窗超时")
        try:
            return _dialog(label, secret)
        finally:
            win32event.ReleaseMutex(mutex)
    finally:
        mutex.Close()


def _dialog(label, secret):
    try:
        import tkinter as tk
        from tkinter import simpledialog
    except ImportError:
        raise RuntimeError("需要 tkinter") from None
    try:
        root = tk.Tk()
        root.withdraw()
        try:
            root.after(120000, root.destroy)
            value = simpledialog.askstring(
                "JumpServer SSH " + current_task.get(),
                label,
                parent=root,
                show="*" if secret else "",
            )
        finally:
            root.destroy()
    except tk.TclError:
        raise EOFError("窗口不可用或等待超时") from None
    if not value:
        raise EOFError("已取消")
    return value


def _commit(row, old):
    inventory.validate(row)
    password = (
        None
        if row["auth_mode"] == "ssh_key"
        else _prompt(
            f"{row['alias']}  {row['host']} → {row['expected_ip']}\n"
            f"为 {row['user']} 保存新密码",
            secret=True,
        )
    )
    with inventory.locked():
        rows = inventory.records(initialize=False)
        current = next((m for m in rows if m["alias"] == row["alias"]), None)
        if current != old or any(m["id"] == row["id"] and m != old for m in rows):
            raise ValueError("登记已变更")
        if old:
            rows.remove(old)
        rows.append(row)
        if password is not None:
            credentials.write(row, password)
        try:
            write_json(
                inventory.home() / "inventory.json", {"version": 1, "machines": rows}
            )
        except Exception:
            if password is not None:
                with suppress(OSError):
                    credentials.delete(row)
            raise
        if old and old["auth_mode"] != "ssh_key":
            with suppress(OSError):
                credentials.delete(old)
    return row


def refresh(machine):
    row = dict(machine, credential_version=machine["credential_version"] + 1)
    if row["auth_mode"] == "token":
        row["user"] = _prompt(f"{row['alias']} 新 Token 用户名")
    return _commit(row, machine)


def register(alias, edit=False):
    old = next((m for m in inventory.records() if m["alias"] == alias), None)
    if edit != bool(old):
        raise ValueError("别名不存在或已登记")
    row = dict(old or {"id": uuid.uuid4().hex, "alias": alias, "credential_version": 0})
    for key, label, default in (
        ("host", "堡垒机地址", ""),
        ("port", "端口", 2222),
        ("expected_ip", "目标 IP", ""),
        ("expected_user", "目标账号（- 表示不指定）", "-"),
        ("auth_mode", "认证方式 route/token/ssh_key", "route"),
        ("user", "SSH 用户名", ""),
        ("known_hosts", "可信主机文件", "known_hosts"),
        ("policy", "权限 readonly/confirm/full", "confirm"),
    ):
        value = row.get(key) or default
        row[key] = input(f"{label} [{value}]: ").strip() or value
    if row["auth_mode"] == "route" and re.fullmatch(
        r"JMS-[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}", row["user"], re.IGNORECASE
    ):
        choice = (
            input(
                "用户名符合临时 Token 格式，切换为 token 以便过期时更新用户名和密码？[Y/n] "
            )
            .strip()
            .lower()
        )
        if choice in ("", "y", "yes"):
            row["auth_mode"] = "token"
        elif choice not in ("n", "no"):
            raise EOFError("未确认认证方式")
    if row["auth_mode"] == "ssh_key":
        default_key = row.get("identity_file", "~/.ssh/jumpserver_agent.pub")
        row["identity_file"] = (
            input(f"代理中已加载密钥的公钥路径 [{default_key}]: ").strip()
            or default_key
        )
    else:
        row.pop("identity_file", None)
    row["port"] = int(row["port"])
    if row["expected_user"] == "-":
        row["expected_user"] = None
    row["credential_version"] += 1
    _commit(row, old)
