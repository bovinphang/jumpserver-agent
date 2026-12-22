"""按本次请求授权，不缓存确认结果。"""

import subprocess
import tempfile
from pathlib import Path

from jumpserver_agent.ssh import prepare_askpass

QUERIES = {"hostname": "hostname", "disk_usage": "df -h"}
FIELDS = {
    "op",
    "machine",
    "task_id",
    "request_id",
    "query",
    "command",
    "script",
    "sudo",
    "timeout",
    "expires_at",
    "deadline",
}


def confirm(message):
    with tempfile.TemporaryDirectory() as directory:
        exe = prepare_askpass(Path(directory))
        try:
            return (
                subprocess.run(
                    [str(exe), "--confirm"],
                    check=False,
                    input=message.encode(),
                    capture_output=True,
                    timeout=120,
                ).returncode
                == 0
            )
        except subprocess.TimeoutExpired:
            return False


def authorize(machine, request, identity):
    snapshot = machine.copy(), request.copy()
    keys = [k for k in ("query", "command", "script") if request.get(k) is not None]
    sudo = request.get("sudo", False)
    if len(keys) != 1 or type(sudo) is not bool or request.keys() - FIELDS:
        raise PermissionError("请求参数无效")
    key = keys[0]
    value = request[key]
    if not isinstance(value, str) or not value.strip() or "\0" in value:
        raise PermissionError("执行内容无效")
    command = QUERIES.get(value) if key == "query" else value
    mode = machine.get("policy", "confirm")
    if not command or mode not in ("readonly", "confirm", "full"):
        raise PermissionError("未知查询或权限模式")
    if key != "query" or sudo:
        if mode == "readonly":
            raise PermissionError("只读模式仅允许固定查询")
        if mode == "confirm":
            message = (
                f"任务 {request.get('task_id', '')}  请求 {request.get('request_id', '')}\r\n"
                f"机器 {machine['alias']} ({machine['expected_ip']})\r\n"
                f"远程账号 {identity}    sudo {'是' if sudo else '否'}\r\n\r\n"
                + command.replace("\r\n", "\n").replace("\n", "\r\n")
            )
            if not confirm(message) or snapshot != (machine, request):
                raise PermissionError("未确认或内容已变化")
    return command, sudo
