import unittest

from jumpserver_agent import ipc


class PipeTests(unittest.TestCase):
    def test_invalid(self):
        for data in (b"[]", b"{", b" " * 10000000, b"null"):
            with self.assertRaises(ValueError):
                ipc.decode(data)


import os
import subprocess
from concurrent.futures import ThreadPoolExecutor
from tempfile import TemporaryDirectory
from unittest.mock import patch


@unittest.skipUnless(os.name == "nt", "需要 Windows 管道")
class Integration(unittest.TestCase):
    def test_interrupted_after_send(self):
        with (
            patch.object(ipc, "connect"),
            patch.object(ipc, "send"),
            patch.object(ipc, "receive", side_effect=KeyboardInterrupt),
        ):
            result = ipc.call({"op": "exec", "machine": "demo", "query": "hostname"})
            self.assertEqual(result["status"], "outcome_unknown")
            self.assertTrue(result["task_id"] and result["request_id"])

    def test_start(self):
        launched = []
        popen = subprocess.Popen

        def run(*a, **kw):
            p = popen(*a, **kw)
            if "jumpserver_agent.daemon" in a[0]:
                launched.append(p)
            return p

        with (
            TemporaryDirectory() as tmp,
            patch.dict(os.environ, JSA_HOME=tmp, JSA_SERVICE_IDLE="2"),
        ):
            with patch.object(subprocess, "Popen", run), ThreadPoolExecutor(5) as pool:
                results = list(pool.map(ipc.call, [{"op": "list"}] * 5))
            self.assertEqual(len(launched), 1)
            self.assertEqual(launched[0].wait(8), 0)
            self.assertTrue(all(r.get("machines") == [] for r in results), results)

    def test_acl(self):
        with TemporaryDirectory() as tmp, patch.dict(os.environ, JSA_HOME=tmp):
            _, sid = ipc.endpoint()
        acl = ipc.attributes(sid).SECURITY_DESCRIPTOR.GetSecurityDescriptorDacl()
        self.assertEqual(acl.GetAceCount(), 1)
        self.assertEqual(acl.GetAce(0)[2], sid)
