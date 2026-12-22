"""用户私有机器清单。"""

import os
import re
from contextlib import contextmanager
from functools import lru_cache
from ipaddress import ip_address
from pathlib import Path

from jumpserver_agent.ssh import private_dir, read_json, write_json


@lru_cache
def _prepare(path):
    private_dir(path)
    return path


def home() -> Path:
    return _prepare(
        Path(os.environ.get("JSA_HOME") or Path.home() / ".jumpserver-agent").resolve()
    )


@contextmanager
def locked():
    with (home() / "inventory.lock").open("a+b") as handle:
        if os.name == "nt":
            import msvcrt

            msvcrt.locking(handle.fileno(), msvcrt.LK_LOCK, 1)
        else:
            import fcntl

            fcntl.flock(handle, fcntl.LOCK_EX)
        yield


def validate(row):
    fields = {
        "id": r"[0-9a-f]{32}",
        "alias": r"[\w][\w.-]{0,127}",
        "host": r"(?!-)[A-Za-z0-9_.:-]+",
        "user": r"(?!-)[A-Za-z0-9_.#@:-]+",
        "policy": "readonly|confirm|full",
        "auth_mode": "route|token|ssh_key",
        "known_hosts": r'[^"\x00-\x1f%]+',
        "expected_ip": r"[a-fA-F0-9.:]+",
    }
    if not isinstance(row, dict):
        raise TypeError("机器记录异常")
    row.setdefault("expected_user", None)
    row.setdefault("policy", "confirm")
    if row.get("auth_mode") == "ssh_key":
        fields["identity_file"] = r'[^"\x00-\x1f%]+\.pub'
        row.setdefault("credential_version", 1)
    if set(row) != set(fields) | {"expected_user", "port", "credential_version"}:
        raise ValueError("字段异常")
    if row["expected_user"] is not None:
        fields["expected_user"] = r"[\w.-]+"
    for key, pattern in fields.items():
        if not isinstance(row[key], str) or not re.fullmatch(pattern, row[key]):
            raise ValueError("非法字段 " + key)
    ip_address(row["expected_ip"])
    if row["auth_mode"] == "ssh_key":
        row["identity_file"] = str(
            (home() / Path(row["identity_file"]).expanduser()).resolve()
        )
        if row["user"].startswith("JMS-"):
            raise ValueError("公钥模式需要资产路由用户名")
    if type(row["port"]) is not int or not 1 <= row["port"] <= 65535:
        raise ValueError("非法端口")
    if type(row["credential_version"]) is not int or row["credential_version"] < 1:
        raise ValueError("非法凭据版本")
    row["known_hosts"] = str((home() / row["known_hosts"]).resolve())


def records(*, initialize=True):
    path = home() / "inventory.json"
    if initialize and not path.exists():
        with locked():
            if not path.exists():
                write_json(path, {"version": 1, "machines": []})
    data = read_json(path)
    if (
        not isinstance(data, dict)
        or set(data) != {"version", "machines"}
        or type(data["version"]) is not int
        or data["version"] != 1
        or not isinstance(data["machines"], list)
    ):
        raise ValueError("清单格式错误")
    rows = data["machines"]
    for row in rows:
        validate(row)
    for key in ("alias", "id"):
        if len({row[key] for row in rows}) != len(rows):
            raise ValueError("机器重复")
    return rows


def load(alias):
    for row in records():
        if row["alias"] == alias:
            return row
    raise ValueError("机器未登记")


def list_machines():
    return [
        {key: row[key] for key in ("alias", "policy", "expected_ip")}
        for row in records()
    ]
