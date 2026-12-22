import unittest
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from tempfile import TemporaryDirectory
from threading import Barrier
from unittest.mock import Mock

from jumpserver_agent.sessions import Sessions


class SessionTests(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.machine = {"host": "example", "policy": "full"}
        self.factory = Mock(
            side_effect=lambda m: Mock(
                identity="test",
                execute=Mock(
                    return_value={"exit_code": 0, "output": "", "truncated": False}
                ),
            )
        )
        self.args = (
            Path(tmp.name),
            lambda a: dict(self.machine, id=a),
            self.factory,
            lambda *a: ("hostname", False),
        )
        self.service = Sessions(*self.args)
        self.request = {
            "op": "exec",
            "machine": "a",
            "task_id": "t",
            "query": "hostname",
        }

    def test_parallel(self):
        barrier = Barrier(3)
        self.service.authorize = lambda *a: (
            barrier.wait(5) and "hostname" or "hostname",
            False,
        )
        with ThreadPoolExecutor(3) as pool:
            replies = list(
                pool.map(
                    self.service.handle,
                    [
                        self.request,
                        dict(self.request, machine="b"),
                        dict(self.request, task_id="u"),
                    ],
                )
            )
        self.assertTrue(all(r["status"] == "completed" for r in replies))
        self.service.authorize = self.args[-1]
        with ThreadPoolExecutor(4) as pool:
            list(pool.map(self.service.handle, [self.request] * 4))
        self.assertEqual(self.factory.call_count, 3)
        self.machine["host"] = "changed"
        self.service.handle(self.request)
        self.assertEqual(self.factory.call_count, 4)

    def test_unknown(self):
        conn = Mock(identity="test")
        conn.execute.side_effect = OSError("secret")
        self.factory.side_effect = lambda m: conn
        for service in [self.service, Sessions(*self.args)]:
            result = service.handle(dict(self.request, request_id="same"))
            self.assertEqual(result["status"], "outcome_unknown")
            self.assertNotIn("secret", str(result))
        conn.execute.assert_called_once()

    def test_expiry(self):
        now = [0]
        self.service.clock = lambda: now[0]

        def approve(*args):
            now[0] = 301
            self.assertFalse(self.service.reap(1))
            return "hostname", False

        self.service.authorize = approve
        self.assertEqual(self.service.handle(self.request)["status"], "expired")
        now[0] += 2
        self.assertTrue(self.service.reap(1))

    def test_expired_while_recording(self):
        self.service.clock = Mock(side_effect=[0, 0, 0, 301, 302])
        conn = Mock(identity="ops")
        self.factory.side_effect = lambda _: conn
        result = self.service.handle(self.request)
        self.assertEqual(result["status"], "expired")
        self.assertEqual(result["error"], "not_sent")
        conn.execute.assert_not_called()
