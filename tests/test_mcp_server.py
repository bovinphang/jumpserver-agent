import asyncio
import os
import sys
import unittest
from importlib.util import find_spec
from tempfile import TemporaryDirectory
from unittest.mock import patch


@unittest.skipUnless(find_spec("mcp"), "未安装 MCP 可选依赖")
class McpTests(unittest.IsolatedAsyncioTestCase):
    @unittest.skipUnless(os.name == "nt", "需要本机 Windows 服务")
    async def test_stdio(self):
        from mcp import ClientSession, StdioServerParameters
        from mcp.client.stdio import stdio_client

        with TemporaryDirectory() as tmp:
            parameters = StdioServerParameters(
                command=sys.executable,
                args=["-m", "jumpserver_agent.mcp_server"],
                env={**os.environ, "JSA_HOME": tmp, "JSA_SERVICE_IDLE": "1"},
            )
            async with (
                stdio_client(parameters) as (r, w),
                ClientSession(r, w) as session,
            ):
                await session.initialize()
                replies = await asyncio.gather(
                    *(session.call_tool("list_machines", {}) for _ in range(2))
                )
                for reply in replies:
                    self.assertFalse(reply.isError)
                    self.assertEqual(reply.structuredContent["machines"], [])
            await asyncio.sleep(2)

    async def test_surface(self):
        from jumpserver_agent.mcp_server import server

        self.assertEqual(
            {t.name for t in await server.list_tools()},
            {"list_machines", "connect", "execute", "status", "disconnect"},
        )
        with patch(
            "jumpserver_agent.ipc.call", return_value={"status": "completed"}
        ) as call:
            await server.call_tool(
                "execute", {"machine": "demo", "task_id": "t", "query": "hostname"}
            )
            self.assertEqual(call.call_args.args[0]["task_id"], "t")
