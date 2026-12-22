"""仅使用一次性合成凭据，验证 Windows 凭据库和编译后的 AskPass。"""

import os
import secrets
import subprocess
import tempfile
import unittest
import uuid
from pathlib import Path

from jumpserver_agent import credentials
from jumpserver_agent.ssh import prepare_askpass


@unittest.skipUnless(os.name == "nt", "需要 Windows")
class CredentialBridge(unittest.TestCase):
    def test_askpass(self):
        machine = {"id": uuid.uuid4().hex, "credential_version": 1, "user": "test"}
        with tempfile.TemporaryDirectory() as tmp:
            exe = prepare_askpass(Path(tmp))
            dummy = secrets.token_hex(24) + "测试"
            credentials.write(machine, dummy)
            try:
                proc = subprocess.run(
                    [str(exe), "Password:"],
                    capture_output=True,
                    check=True,
                    timeout=10,
                    env={
                        **os.environ,
                        "JSA_TARGET": credentials.target(machine),
                        "JSA_CANCEL": str(Path(tmp) / "cancel"),
                    },
                )
                self.assertTrue(proc.stdout.strip() == dummy.encode())
                self.assertFalse(proc.stderr)
            finally:
                credentials.delete(machine)
