"""Windows 通用凭据。读取仅在 AskPass 中完成。"""

import ctypes as c
from ctypes import wintypes as w


class _Credential(c.Structure):
    _fields_ = [
        ("Flags", w.DWORD),
        ("Type", w.DWORD),
        ("TargetName", w.LPWSTR),
        ("Comment", w.LPWSTR),
        ("LastWritten", w.FILETIME),
        ("CredentialBlobSize", w.DWORD),
        ("CredentialBlob", c.c_void_p),
        ("Persist", w.DWORD),
        ("AttributeCount", w.DWORD),
        ("Attributes", c.c_void_p),
        ("TargetAlias", w.LPWSTR),
        ("UserName", w.LPWSTR),
    ]


def target(machine):
    return f"JumpServerAgent/{machine['id']}/{machine['credential_version']}"


def write(machine, password):
    if not password or "\0" in password:
        raise ValueError("密码无效")
    blob = c.create_string_buffer(password.encode("utf-16-le"))
    try:
        cred = _Credential(
            Type=1,
            TargetName=target(machine),
            UserName=machine["user"],
            CredentialBlobSize=c.sizeof(blob) - 1,
            CredentialBlob=c.addressof(blob),
            Persist=2,
        )
        if not c.WinDLL("Advapi32", use_last_error=True).CredWriteW(c.byref(cred), 0):
            raise c.WinError(c.get_last_error())
    finally:
        c.memset(blob, 0, c.sizeof(blob))


def delete(machine):
    if not c.WinDLL("Advapi32", use_last_error=True).CredDeleteW(
        c.c_wchar_p(target(machine)), 1, 0
    ):
        raise c.WinError(c.get_last_error())
