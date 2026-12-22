"""当前用户私有的本地 Windows 管道，4 字节长度加 UTF-8 JSON。"""

import hashlib
import json
import os
import subprocess
import sys
import time
from contextlib import contextmanager

from .sessions import normalize, response

if os.name == "nt":
    __all__ = ["call", "pipe"]
    import pywintypes
    import win32api
    import win32file as file
    import win32pipe as pipe
    import win32security as security


def endpoint():
    from .inventory import home

    token = security.OpenProcessToken(win32api.GetCurrentProcess(), 8)
    sid = security.GetTokenInformation(token, security.TokenUser)[0]
    name = security.ConvertSidToStringSid(sid)
    suffix = hashlib.sha256(str(home()).encode()).hexdigest()[:24]
    return rf"\\.\pipe\jsa-{name}-{suffix}", sid


def attributes(sid):
    attr = pywintypes.SECURITY_ATTRIBUTES()
    acl = security.ACL()
    acl.AddAccessAllowedAce(security.ACL_REVISION, 0x1F01FF, sid)
    sd = security.SECURITY_DESCRIPTOR()
    sd.SetSecurityDescriptorOwner(sid, False)
    sd.SetSecurityDescriptorDacl(True, acl, False)
    attr.SECURITY_DESCRIPTOR = sd
    return attr


def decode(data, limit=262144):
    if len(data) > limit:
        raise ValueError
    obj = json.loads(data.decode("utf-8"))
    if type(obj) != dict:
        raise ValueError
    return obj


def send(handle, obj, limit=262144):
    data = json.dumps(obj, ensure_ascii=False).encode()
    if len(data) > limit:
        raise ValueError
    file.WriteFile(handle, len(data).to_bytes(4, "little") + data)


def receive(handle, limit=262144):
    def read(n):
        data = bytearray()
        while len(data) < n:
            chunk = file.ReadFile(handle, min(n - len(data), 65536))[1]
            if not chunk:
                raise EOFError
            data.extend(chunk)
        return data

    n = int.from_bytes(read(4), "little")
    if n > limit:
        raise ValueError
    return decode(read(n), limit)


@contextmanager
def lock(name):
    import msvcrt

    from .inventory import home

    with (home() / name).open("a+b") as f:
        msvcrt.locking(f.fileno(), msvcrt.LK_LOCK, 1)
        yield


def connect():
    path, sid = endpoint()
    with lock("startup.lock"):
        end = time.monotonic() + 8
        launched = False
        while True:
            try:
                h = file.CreateFile(path, 0xC0000000, 0, None, 3, 0x100000, None)
                owner = security.GetSecurityInfo(
                    h, security.SE_KERNEL_OBJECT, security.OWNER_SECURITY_INFORMATION
                ).GetSecurityDescriptorOwner()
                if owner != sid:
                    h.Close()
                    raise PermissionError
                return h
            except pywintypes.error as e:
                if e.winerror not in (2, 231):
                    raise OSError from None
                if time.monotonic() >= end:
                    raise TimeoutError
                if e.winerror == 2 and not launched:
                    subprocess.Popen(
                        [sys.executable, "-m", "jumpserver_agent.daemon"],
                        stdin=subprocess.DEVNULL,
                        stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                        creationflags=subprocess.CREATE_NO_WINDOW,
                    )
                    launched = True
                time.sleep(0.05)


def call(request):
    req = normalize(request)
    if os.name != "nt":
        return response(req, "failed", error="WindowsOnly")
    sent = False
    try:
        h = connect()
        try:
            sent = True
            send(h, req)
            return receive(h, 32 << 20)
        finally:
            h.Close()
    except KeyboardInterrupt:
        return response(
            req, "outcome_unknown" if sent and req["op"] == "exec" else "cancelled"
        )
    except Exception:  # noqa: BLE001 - 发送后异常必须报告结果未知
        return response(
            req,
            "outcome_unknown" if sent and req["op"] == "exec" else "failed",
            error="LocalServiceError",
        )
