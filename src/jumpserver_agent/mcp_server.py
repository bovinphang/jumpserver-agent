"""MCP 标准输入输出适配器。"""

import asyncio
from typing import Any, Literal

from mcp.server.fastmcp import FastMCP

from .cli import invoke

server = FastMCP("jumpserver-agent")


@server.tool()
async def list_machines() -> dict[str, Any]:
    """列出已登记机器，不返回凭据。"""
    return await asyncio.to_thread(invoke, "list")


@server.tool()
async def connect(machine: str, task_id: str | None = None) -> dict[str, Any]:
    """核对目标并连接，保留返回的 task_id。"""
    return await asyncio.to_thread(invoke, "connect", machine, task_id)


@server.tool()
async def execute(
    machine: str,
    task_id: str | None = None,
    query: Literal["hostname", "disk_usage"] | None = None,
    command: str | None = None,
    script: str | None = None,
    sudo: bool = False,
    timeout: int = 300,
) -> dict[str, Any]:
    """选择 query、command、script 文本之一。结果未知时禁止重发。"""
    if sum(v is not None for v in (query, command, script)) != 1:
        raise ValueError("须指定一种执行内容")
    return await asyncio.to_thread(
        invoke,
        "exec",
        machine,
        task_id,
        query=query,
        command=command,
        script=script,
        sudo=sudo,
        timeout=timeout,
    )


@server.tool()
async def status(
    machine: str, task_id: str, request_id: str | None = None
) -> dict[str, Any]:
    """查询当前任务的连接状态。"""
    return await asyncio.to_thread(
        invoke, "status", machine, task_id, request_id=request_id
    )


@server.tool()
async def disconnect(machine: str, task_id: str) -> dict[str, Any]:
    """释放当前任务的指定连接。"""
    return await asyncio.to_thread(invoke, "disconnect", machine, task_id)


def main():
    server.run(transport="stdio")


if __name__ == "__main__":
    main()
