"""双入口与会话、权限集成，隔离外部 SSH。"""

import unittest
from importlib.util import find_spec
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import Mock, patch

from jumpserver_agent import cli, policy
from jumpserver_agent.sessions import Sessions


class Acceptance(unittest.IsolatedAsyncioTestCase):
    @unittest.skipUnless(find_spec("mcp"), "未安装 MCP")
    async def test_shared_session(self):
        from jumpserver_agent import mcp_server

        with TemporaryDirectory() as tmp:
            machine = {
                "id": "a",
                "alias": "demo",
                "expected_ip": "192.0.2.1",
                "policy": "confirm",
            }
            conn = Mock(identity="ops")
            conn.execute.return_value = {
                "exit_code": 0,
                "output": "demo",
                "truncated": False,
            }
            factory = Mock(return_value=conn)
            svc = Sessions(
                Path(tmp), lambda _: machine.copy(), factory, policy.authorize
            )
            with (
                patch("jumpserver_agent.ipc.call", side_effect=svc.handle),
                patch("jumpserver_agent.policy.confirm", return_value=False),
            ):
                task = cli.invoke("connect", "demo")["task_id"]
                result = await mcp_server.execute("demo", task, query="hostname")
                self.assertEqual(result["output"], "demo")
                self.assertEqual(
                    cli.invoke(
                        "status", "demo", "other", request_id=result["request_id"]
                    )["request_state"],
                    "unknown",
                )
                self.assertEqual(
                    cli.invoke("status", "demo", task, request_id=result["request_id"])[
                        "request_state"
                    ],
                    "completed",
                )
                self.assertEqual(
                    (await mcp_server.execute("demo", task, command="date"))["status"],
                    "denied",
                )
                conn.execute.assert_called_once()
                factory.assert_called_once()
                self.assertFalse(
                    (await mcp_server.disconnect("demo", task))["connected"]
                )
                conn.close.assert_called_once()

    def test_expired_or_changed(self):
        with TemporaryDirectory() as tmp:
            row = {"id": "a", "policy": "confirm"}
            conn = Mock(identity="ops")
            svc = Sessions(
                Path(tmp),
                lambda _: row.copy(),
                lambda _: conn,
                Mock(return_value=("date", False)),
            )
            req = {"op": "exec", "machine": "demo", "command": "date"}
            svc.clock = Mock(side_effect=[0, 0, 301, 302])
            self.assertEqual(svc.handle(req)["status"], "expired")
            svc.clock = lambda: 0
            svc.authorize = lambda *_: row.update(policy="readonly") or ("date", False)
            self.assertEqual(svc.handle(req)["status"], "failed")
            conn.execute.assert_not_called()
