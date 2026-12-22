"""供本机 Agent 使用的 OpenSSH 会话桥；仅使用 Python 标准库。"""

import base64
import ipaddress
import json
import os
import re
import subprocess
import time
import uuid
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent


def write_json(path: Path, value: Any) -> None:
    temp = path.with_name(path.name + "." + uuid.uuid4().hex + ".tmp")
    temp.write_text(json.dumps(value, ensure_ascii=False), encoding="utf-8")
    try:
        for attempt in range(10):
            try:
                os.replace(temp, path)
                return
            except PermissionError:
                if attempt == 9:
                    raise
                time.sleep(0.02)
    finally:
        temp.unlink(missing_ok=True)


def read_json(path: Path) -> Any:
    return json.loads(path.read_text(encoding="utf-8-sig"))


def private_dir(path: Path) -> None:
    path.mkdir(parents=True, exist_ok=True)
    if os.name == "nt":
        sid = subprocess.check_output(
            [
                "powershell.exe",
                "-NoProfile",
                "-NonInteractive",
                "-Command",
                "[System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value",
            ],
            text=True,
        ).strip()
        subprocess.run(
            [
                "icacls.exe",
                str(path),
                "/inheritance:r",
                "/grant:r",
                "*" + sid + ":(OI)(CI)F",
            ],
            check=True,
            capture_output=True,
        )
    else:
        path.chmod(0o700)


def ssh_args(config: dict[str, Any], askpass: Path | str) -> list[str]:
    # 忽略个人 ssh_config，避免代理命令、复用连接或不安全选项覆盖固定策略。
    trusted = config["known_hosts"].replace("\\", "/")
    if '"' in trusted or "\n" in trusted or "\r" in trusted:
        raise ValueError("可信主机文件路径含非法字符")
    args = [
        "ssh",
        "-F",
        "NUL" if os.name == "nt" else "/dev/null",
        "-tt",
        "-o",
        "ConnectTimeout=15",
        "-o",
        "ServerAliveInterval=30",
        "-o",
        "ServerAliveCountMax=3",
        "-o",
        "StrictHostKeyChecking=yes",
        "-o",
        'UserKnownHostsFile="' + trusted + '"',
        "-o",
        "GlobalKnownHostsFile=" + ("NUL" if os.name == "nt" else "/dev/null"),
        "-o",
        "UpdateHostKeys=no",
        "-o",
        "ForwardAgent=no",
        "-o",
        "ClearAllForwardings=yes",
        "-o",
        "ControlMaster=no",
    ]
    if config.get("auth_mode") == "ssh_key":
        return args + [
            "-o",
            "PubkeyAuthentication=yes",
            "-o",
            "IdentitiesOnly=yes",
            "-o",
            "PasswordAuthentication=no",
            "-o",
            "PreferredAuthentications=publickey,keyboard-interactive",
            "-i",
            config["identity_file"],
            "-p",
            str(config["port"]),
            "-l",
            config["user"],
            config["host"],
        ]
    return args + [
        "-o",
        "PubkeyAuthentication=no",
        "-o",
        "PreferredAuthentications=keyboard-interactive,password",
        "-o",
        "NumberOfPasswordPrompts=1",
        "-p",
        str(config["port"]),
        config["user"] + "@" + config["host"],
    ]


def command_payload(command: str, token: str, sudo: bool = False) -> str:
    encoded = base64.b64encode(command.replace("\r\n", "\n").encode("utf-8")).decode(
        "ascii"
    )
    parts = ["__rw_payload=''"]
    for offset in range(0, len(encoded), 2000):
        parts.append(
            '__rw_payload="${__rw_payload}' + encoded[offset : offset + 2000] + '"'
        )
    parts += [
        "printf '\\n"
        + token
        + ":BEGIN\\n'; (printf '%s' \"$__rw_payload\" | base64 -d | "
        + ("sudo -n bash" if sudo else "bash")
        + "); printf '\\n"
        + token
        + ':%s\\n\' "$?"',
        "unset __rw_payload",
    ]
    return "\n".join(parts) + "\n"


def identity_payload(expected_ip: str, token: str) -> str:
    ipaddress.ip_address(expected_ip)
    # 空格包围匹配完整地址，不允许 192.0.2.9 匹配 192.0.2.93。
    return (
        "stty -echo\n__rw_ips=$(hostname -I)\n"
        'case " $__rw_ips " in *\' ' + expected_ip + " '*) ;; *) "
        "printf '目标 IP 校验失败\\n'; exit 97;; esac\n"
        "printf '目标地址: %s\\n' \"$__rw_ips\"; LC_ALL=C id\n"
        "printf '\\n" + token + ":0\\n'\n"
    )


class ResultParser:
    """只识别独立行的随机完成标记；保留有界输出，持续排空 SSH。"""

    def __init__(self, token: str, limit: int = 8 * 1024 * 1024) -> None:
        self.pattern = re.compile(
            rb"^" + re.escape(token.encode("ascii")) + rb":([0-9]{1,3})\r?$"
        )
        self.buffer = b""
        self.begin = token.encode("ascii") + b":BEGIN"
        self.output = b""
        self.limit = limit
        self.truncated = False

    def append(self, data: bytes) -> None:
        available = self.limit - len(self.output)
        self.output += data[:available]
        self.truncated |= len(data) > available

    def feed(self, data: bytes) -> int | None:
        self.buffer += data
        while b"\n" in self.buffer:
            line, self.buffer = self.buffer.split(b"\n", 1)
            if line.rstrip(b"\r") == self.begin:
                # 忽略交互式 shell 在执行前写出的提示符和终端控制序列。
                self.output = b""
                self.truncated = False
                continue
            match = self.pattern.fullmatch(line)
            if match:
                return int(match.group(1))
            self.append(line + b"\n")
        # 保护无换行的大输出，同时保留足以识别标记的尾部。
        if len(self.buffer) > 4096:
            self.append(self.buffer[:-512])
            self.buffer = self.buffer[-512:]
        return None


def prepare_askpass(directory: Path) -> Path:
    if os.name != "nt":
        raise ValueError("当前认证弹窗仅支持 Windows；请在 Windows 本机启动")
    exe = directory / "ssh-askpass.exe"
    compiler = (
        Path(os.environ["WINDIR"]) / "Microsoft.NET/Framework64/v4.0.30319/csc.exe"
    )
    if not compiler.exists():
        raise ValueError("缺少 .NET Framework C# 编译器: " + str(compiler))
    # 每次从可审阅源码重建，不提交二进制。
    subprocess.run(
        [
            str(compiler),
            "/nologo",
            "/target:winexe",
            "/out:" + str(exe),
            "/reference:System.Windows.Forms.dll",
            "/reference:System.Drawing.dll",
            str(HERE / "ssh-askpass.cs"),
        ],
        check=True,
        capture_output=True,
    )
    return exe
