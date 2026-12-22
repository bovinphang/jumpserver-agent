# JumpServer Agent

[简体中文](README.zh-CN.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md) · [MIT](LICENSE)

An AI agent-friendly SSH client for JumpServer with CLI and MCP support, public key authentication, concurrent multi-host connections, session reuse, and granular access control.

Run on Windows and connect to authorized Linux hosts through JumpServer. The client expects a direct route into a shell. Interactive asset menus are unsupported. This is an independent community project.

## Install

Use Python 3.10+ with Tk, Windows OpenSSH, and the 64-bit .NET Framework 4.x C# compiler for local authentication dialogs. The remote shell needs Bash, base64, hostname -I and id.

From the repository root in PowerShell, install the CLI and optional MCP server. For CLI only, install `.` instead of `.[mcp]`.

```powershell
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install ".[mcp]"
.\.venv\Scripts\Activate.ps1
jsa --help
```

## Connect to your first host

1. Obtain a verified gateway host key from your administrator. Supply the absolute path to your known_hosts file during registration. Use `[gateway.example.org]:2222` for a nonstandard port.
2. Run `jsa add demo-a`. Enter the gateway address and port, expected target IP and Linux username, and choose an authentication mode. Start with `readonly`. See the [example inventory](config.example.json) for field names.
3. For `ssh_key`, register the public key in JumpServer, load its encrypted private key into Windows ssh-agent, then provide the public .pub path and full routing username. For `route`, provide the routing username and enter your login password in the local dialog. For `token`, use the temporary connection username and password. Complete any MFA prompt locally.

```powershell
jsa list
$session = jsa connect demo-a | ConvertFrom-Json
if (-not $session.connected) { throw "Check registration and gateway trust" }
$task = $session.task_id
try {
    jsa exec demo-a --query hostname --task $task
    jsa exec demo-a --query disk_usage --task $task
} finally {
    jsa disconnect demo-a --task $task
}
```

Use `jsa edit demo-a` to change settings. Each task and machine pair has a separate connection. Commands within a pair run sequentially in fresh Bash processes. Different machines can run concurrently. The background service starts on demand. Set `JSA_SESSION_IDLE` and `JSA_SERVICE_IDLE` before startup to change idle limits in seconds (600 and 60 by default).

## Agent integration

Use the [Skill](skills/jumpserver-agent/SKILL.md) with `jsa` on PATH, or configure an MCP stdio client to run the absolute path to `.venv\Scripts\jsa-mcp.exe` with no arguments. Tools include `list_machines`, `connect`, `execute`, `status` and `disconnect`. Pass one of query, command or script to execute. Reuse task_id across CLI and MCP under the same Windows user and configuration directory.

Check status, exit_code and truncated. If the outcome is unknown, verify the remote state before considering a retry. Use `jsa status demo-a --task $task --request $requestId` to inspect the completion record.

## Development

The Python package and C# dialog source live in `src/jumpserver_agent/`. From the repository root, activate your virtual environment and install in editable mode so the CLI and background processes use the working tree.

```powershell
python -m pip install -e ".[mcp]" ruff mypy
python -X utf8 -m unittest discover -s tests -v
python -m compileall -q src/jumpserver_agent
ruff check src tests
mypy --ignore-missing-imports src/jumpserver_agent
python -m pip wheel --no-deps . -w dist
```

The Windows integration tests use a temporary synthetic credential and do not connect to remote machines.
