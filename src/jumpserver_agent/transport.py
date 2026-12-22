"""保持已验证的 OpenSSH 会话，连接中断时不重放命令。"""

import os
import re
import subprocess
import tempfile
import threading
import time
import uuid
from pathlib import Path

from jumpserver_agent.ssh import (
    ResultParser,
    command_payload,
    identity_payload,
    prepare_askpass,
    ssh_args,
)


class CredentialsChanged(RuntimeError):
    pass


class AuthenticationFailed(ConnectionError):
    pass


class VerificationError(PermissionError):
    pass


class Transport:
    def __init__(self, machine):
        self.proc = self.temp = None
        try:
            self._open(machine)
            token = "READY_" + uuid.uuid4().hex
            result = self._exchange(
                identity_payload(machine["expected_ip"], token), token, 180
            )
            users = re.findall(r"(?m)^uid=\d+\(([^)\r\n]+)\)", result["output"])
            if result["exit_code"] or not users:
                raise VerificationError("未能核验远程身份")
            self.identity = users[-1]
            if (
                machine.get("expected_user")
                and machine["expected_user"] != self.identity
            ):
                raise VerificationError("远程账号不匹配")
        except AuthenticationFailed:
            self.close()
            if machine.get("auth_mode") == "ssh_key":
                raise VerificationError(
                    "公钥或二次认证失败，请检查公钥登记、路由和 MFA"
                ) from None
            from .registration import refresh

            if refresh(machine):
                raise CredentialsChanged("登录凭据已更新") from None
            raise PermissionError("取消认证") from None
        except BaseException:
            self.close()
            raise

    def _open(self, machine):
        from .credentials import target
        from .registration import current_task

        use_key = machine.get("auth_mode") == "ssh_key"
        if use_key:
            public = Path(machine["identity_file"])
            if (
                not public.is_file()
                or public.suffix != ".pub"
                or subprocess.run(
                    ["ssh-add", "-T", str(public)],
                    check=False,
                    capture_output=True,
                    timeout=10,
                ).returncode
            ):
                raise VerificationError(
                    "请检查 .pub 文件并在 Windows ssh-agent 加载对应密钥"
                )
        host = machine["host"]
        if machine["port"] != 22:
            host = f"[{host}]:{machine['port']}"
        if subprocess.run(
            ["ssh-keygen", "-F", host, "-f", machine["known_hosts"]],
            check=False,
            capture_output=True,
            timeout=10,
        ).returncode:
            raise VerificationError(
                "未找到可信主机记录，请人工核验主机指纹并更新 known_hosts"
            )
        self.temp = tempfile.TemporaryDirectory()
        directory = Path(self.temp.name)
        exe = prepare_askpass(directory)
        self.cancel = directory / "cancel"
        env = dict(
            os.environ,
            SSH_ASKPASS=str(exe),
            SSH_ASKPASS_REQUIRE="force",
            DISPLAY="jsa",
            JSA_ALIAS=machine.get("alias", "") + "  " + current_task.get(),
            JSA_TARGET="" if use_key else target(machine),
            JSA_CANCEL=str(self.cancel),
        )
        self.proc = subprocess.Popen(
            ssh_args(machine, exe),
            env=env,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
        )

    def _exchange(self, payload, token, timeout):
        parser = ResultParser(token)
        proc = self.proc
        timer = threading.Timer(timeout, proc.kill)
        timer.start()
        try:
            proc.stdin.write(payload.encode())
            proc.stdin.flush()
            while chunk := proc.stdout.read1(16384):
                code = parser.feed(chunk)
                if code is not None:
                    return {
                        "exit_code": code,
                        "output": parser.output.decode(errors="replace"),
                        "truncated": parser.truncated,
                    }
            if self.cancel.exists():
                raise EOFError("取消认证")
            if not timer.is_alive():
                raise TimeoutError("SSH 超时")
            if token.startswith("READY_") and (
                b"Host key verification failed" in parser.output
                or b"REMOTE HOST IDENTIFICATION HAS CHANGED" in parser.output
            ):
                raise VerificationError("主机密钥异常，请通过可信渠道核验指纹")
            if (
                token.startswith("READY_")
                and "目标 IP 校验失败".encode() in parser.output
            ):
                raise VerificationError("目标 IP 不匹配，请核实机器登记信息")
            if token.startswith("READY_") and b"Permission denied" in parser.output:
                raise AuthenticationFailed("认证失败")
            raise ConnectionError("SSH 中断，请核验主机密钥和目标地址")
        finally:
            timer.cancel()

    def execute(self, command, sudo=False, timeout=300):
        token = "DONE_" + uuid.uuid4().hex
        return self._exchange(command_payload(command, token, sudo), token, timeout)

    def alive(self):
        return self.proc is not None and self.proc.poll() is None

    def close(self):
        if self.proc:
            self.proc.kill()
            self.proc.wait()
            self.proc.stdout.close()
            self.proc.stdin.close()
            self.proc = None
        if self.temp:
            # Windows 上遗留的 OTP 窗口会锁住正在运行的 exe。
            if hasattr(self, "cancel"):
                self.cancel.touch()
            for attempt in range(20):
                try:
                    self.temp.cleanup()
                    break
                except PermissionError:
                    if attempt == 19:
                        raise
                    self.cancel.touch()
                    time.sleep(0.1)
            self.temp = None
