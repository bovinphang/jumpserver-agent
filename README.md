# JumpServer Agent CLI

[![MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/LICENSE)
[![Go](https://img.shields.io/badge/Go-%3E%3D1.26.7-00ADD8.svg)](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/go.mod)
[![npm](https://img.shields.io/npm/v/@bovinphang/jumpserver-agent-cli.svg)](https://www.npmjs.com/package/@bovinphang/jumpserver-agent-cli)

[English](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/README.md) · [简体中文](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/README.zh-CN.md)

**Inspect authorized Linux hosts behind JumpServer from your terminal or a trusted AI agent.** `jsa` is an independent community CLI. Start with read-only checks, compare hosts and follow pending tasks without sending credentials to a chat.

[Install](#install) · [AI agents](#agents) · [Skills](#skills) · [MCP](#mcp) · [Access](#access) · [Commands](#commands) · [Examples](#examples) · [Automation](#automation) · [Security](#security) · [Contribute](#contribute)

## Why use jsa?

- **Start with a question.** Check which filesystem is filling up or compare load across hosts with built-in queries. New assets default to `readonly`.
- **Keep the same workflow across tools.** Use the CLI directly, install six skills for an agent, or expose tools over MCP. The same asset policies apply.
- **Follow one operation to completion.** When JumpServer requests verification or approval, keep the task ID and check its status instead of submitting the operation again.

## Features

| Area | What you can do | Entry point |
| --- | --- | --- |
| Inventory | Register, import, search or sync authorized assets | `jsa assets` |
| Inspection | Query system, CPU, memory, disk, network and systemd services | `jsa inspect` |
| Access | Check API identity and manage per-asset permissions | `jsa auth`, `jsa policy` |
| Operations | Reuse SSH connections and submit authorized commands or scripts | `jsa sessions`, `jsa exec` |
| Tasks | Check status, read logs or cancel pending work | `jsa tasks` |
| Integration | Configure clients and discover commands as JSON | `jsa skills`, `jsa mcp`, `jsa schema` |

## Architecture

```mermaid
flowchart LR
  T[Terminal] --> C[jsa CLI]
  A[AI agent] -->|Skills| C
  A -->|stdio| M[jsa mcp serve]
  M --> C
  C -->|Local IPC| D[User daemon]
  D -->|HTTPS| API[JumpServer API]
  D -->|SSH| G[JumpServer gateway]
  G --> H[Authorized Linux host]
```

API discovery uses HTTPS. Inspections run through the SSH gateway. The local daemon manages connections and tasks over a private Unix socket or a Windows named pipe. API and SSH identities are separate.

<a id="install"></a>
## Installation and quick start

**Client:** Windows, macOS or Linux on amd64 (Intel/AMD x64) or arm64 (including Apple Silicon). **Target:** Linux with a fixed IP and account, POSIX shell, `hostname -I`, `id` and standard system utilities. The gateway must support SSH exec. Interactive asset selection menus are unsupported.

### Install with npm

Starting with 1.0.3, use Node.js 20+ with npm optional dependencies enabled. npm installs the native package for your platform without contacting GitHub. If it is missing, reinstall with `--include=optional`.

```sh
npm install -g @bovinphang/jumpserver-agent-cli
jsa version
```

### Download a binary

Choose the matching archive from [Releases](https://github.com/bovinphang/jumpserver-agent-cli/releases). Check its SHA-256 against a trusted `checksums.txt` before extracting. Version 1.0.1 is unsigned and not notarized. Run `.\jsa.exe version` on Windows or `./jsa version` on macOS/Linux, then add the directory to `PATH`. No runtime is required.

<details>
<summary>Offline installation and upgrades</summary>

From a trusted source checkout, place all six release archives and `checksums.txt` in `dist/`. Use the script for your platform. The examples target 1.0.1.

```powershell
$env:JSA_RELEASE_DIR = (Resolve-Path .\dist).Path
pwsh -File .\scripts\install.ps1 -Version 1.0.1
```

```sh
export JSA_RELEASE_DIR="$PWD/dist"
sh scripts/install.sh 1.0.1
```

Before upgrading, run `jsa daemon stop` and back up your configuration. Use the same installation channel. See the [release guide](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/release.md).

</details>

### Run your first read-only check

1. Obtain verified OpenSSH gateway keys from your administrator. Save them in `~/.jsa/known_hosts` or select a file in the wizard. Use `[host]:port` for a nonstandard port. Load your private key into the local `ssh-agent` if using public key authentication.
2. Run `jsa init`. Choose API discovery, manual registration, version 1 YAML import or a restricted SSH command (`ssh [-p PORT] ROUTE_USER@GATEWAY`). The wizard parses the command without running it. Legacy JSON configurations cannot be imported.
3. Check the configuration and list assets. Verify the address and account, then replace `production-01` throughout this guide with the unique ID from your inventory.

```sh
jsa doctor
jsa assets list
jsa inspect disk production-01
```

If the check requests verification, follow the [pending task workflow](#pending).

### Update the CLI and skills

The update command is available starting in 1.1.0. For earlier versions, first upgrade using the original installation method. For example, global npm users can run `npm install -g @bovinphang/jumpserver-agent-cli@latest`.

```sh
jsa update --check --json
jsa update
jsa update --skills-layout suite
jsa update --skills-layout separate
```

Global npm and pnpm installs use their original package manager. Standalone binaries use stable GitHub releases with SHA-256 verification. Updates preserve each client's layout and sync only existing managed installations. Check mode is read-only and cannot be combined with a layout.

Review conflicts before using `jsa update --force`. It reinstalls the latest version and backs up modified managed skills before replacing them. Partial failures return a nonzero exit code. Fix the reported issue and rerun the command to retry.

<a id="agents"></a>
## Quick start for AI agents

Complete `jsa init` yourself and verify a read-only check first. Use skills when the agent can run shell commands, or MCP when the client calls structured tools. Choose one route per request to avoid duplicate submissions.

Supported configuration adapters are `codex`, `claude`, `cursor` and `openclaw`. Replace `codex` below with your client ID. Preview the paths, then run the command with `--apply` only after reviewing the changes. Verify the result in the client.

<a id="skills"></a>
## Agent Skills

Disable any previously installed `jumpserver-agent` skill before enabling the [six bundled skills](https://github.com/bovinphang/jumpserver-agent-cli/tree/main/skills).

```sh
jsa skills list
jsa skills install --client codex
jsa skills install --client codex --apply
```

| Skill | Purpose |
| --- | --- |
| `jsa-shared` | Shared identity, authorization and waiting rules |
| `jsa-assets` | Find assets and check sessions |
| `jsa-auth` | Check login state and hand verification to the user |
| `jsa-inspect` | Run preset read-only checks |
| `jsa-exec` | Submit permitted commands or scripts |
| `jsa-tasks` | Check or cancel pending tasks |

<a id="mcp"></a>
## MCP integration

```sh
jsa mcp install --client codex
jsa mcp install --client codex --apply
jsa mcp status --client codex
```

For manual setup, use this stdio server entry in the client's own configuration format. Ensure the client can find `jsa` on its `PATH`. After reloading, look for `jsa_assets_search` and `jsa_inspect`.

```json
{
  "command": "jsa",
  "args": ["mcp", "serve"]
}
```

To remove an integration, preview `jsa skills uninstall --client codex` or `jsa mcp uninstall --client codex`, then repeat with `--apply`.

<a id="access"></a>
## Authentication and permissions

For API discovery, use HTTPS with an access key, a short-lived token obtained with a username and password, or an existing token. Sign in from your own terminal. Sync updates API assets and preserves manual entries. Skip this step for manually registered SSH assets.

```sh
jsa auth status
jsa auth login
jsa assets sync
```

| Policy | Local behavior |
| --- | --- |
| `readonly` | Default. Only preset inspection queries are allowed on the host. |
| `confirm` | The user confirms each custom operation. |
| `full` | Skips routine local confirmation for authorized operations. Use with care. |

Only change policy yourself in a trusted interactive terminal. For example, `jsa policy set production-01 confirm` enables per-operation confirmation. Restore read-only access with `jsa policy reset production-01`. JumpServer permissions still apply. A change awaiting verification still needs confirmation afterward.

<a id="pending"></a>
## Follow a pending task

```mermaid
flowchart TD
  A[Verify asset ID and account] --> B{Policy permits request?}
  B -->|No| X[Stop and review permissions]
  B -->|Yes| C{Request state}
  C -->|Ready| D[Run inspection]
  C -->|Verification| E[Verify locally]
  C -->|Approval| F[Wait for approval]
  E --> G[Check original task ID]
  F --> G
  D --> H[Review result or error]
  G --> H
```

For a read-only inspection, CLI exit code **7** means the request is pending. Keep `meta.task_id` from the JSON result. Replace `TASK_ID` below with that value.

- **Verification:** follow the terminal prompt or take over in the local browser for MCP. Without a browser, run `jsa auth verify TASK_ID` under the same OS account in a trusted terminal.
- **Approval:** you can close the terminal. If no trusted status URL is available, check JumpServer directly.
- **Unknown outcome:** check the original task and verify the remote state before deciding what to do. Cancellation cannot undo a completed operation.

```sh
jsa tasks list
jsa tasks status TASK_ID --json
```

<a id="commands"></a>
## Command reference

Use `jsa --help` to browse groups and `jsa inspect --help` to explore a group. Replace sample IDs before running commands.

| Goal | Example |
| --- | --- |
| Check the gateway configuration | `jsa doctor` |
| Find an asset and verify its details | `jsa assets search production` · `jsa assets get production-01` |
| List connections or disconnect | `jsa sessions list` · `jsa sessions disconnect production-01` |
| Inspect memory | `jsa inspect memory production-01` |
| Run a custom command if permitted | `jsa exec production-01 --command "uptime"` |
| Review a task | `jsa tasks logs TASK_ID` |
| Check the local daemon | `jsa daemon status` |

<a id="examples"></a>
## Operations examples

### Find a full filesystem

```sh
jsa inspect disk production-01 --json
```

Compare `usage_percent` and `available_kib` by mount point. A full data volume can coexist with a healthy root filesystem. This check does not delete files.

### Compare load across hosts

```sh
jsa inspect cpu production-01 production-02 --json
```

Compare load averages alongside online processor counts. Load average is not a CPU utilization percentage. Check that each host returned a result before ranking them.

### Check a service in context

```sh
jsa inspect service production-01 --service nginx.service
jsa inspect all production-01 --service nginx.service --json
```

The first command checks the systemd unit. The second adds system, CPU, memory, disk and network information. Omit `--service` for a general inspection without systemd.

## AI conversations

*Illustrative conversations with simulated results. No live assets were queried.*

> **You:** Check disk space on production-01. Report mounts above 85%. Do not change anything.
>
> **Agent:** `/data` is at 92%. The root filesystem is at 54%. Only `/data` crossed your threshold. I ran the disk inspection and made no changes.

> **You:** Check nginx.service on production-02.
>
> **Agent:** The request is waiting for verification. Please complete the prompt locally. Keep the verification link and code private. I can check the original task when you are ready.
>
> **You:** Done. Check the same task.
>
> **Agent:** The task completed. systemd reports `active` / `running`. I did not submit a second inspection.

<a id="automation"></a>
## Advanced usage

### JSON and exit codes

```sh
jsa schema --json
jsa inspect disk production-01 --json --non-interactive --timeout 30s
```

`--json` returns one result object. Read `ok`, `status` and `code` first. Depending on the outcome, `data` holds results, `message` explains an error and `meta` carries context such as a task ID. `--non-interactive` disables terminal prompts. `--timeout` limits the caller's wait and does not prove a remote operation stopped.

| Exit | Meaning |
| --- | --- |
| 0 | Success |
| 1 / 2 | Other error / invalid configuration |
| 3 / 4 | Authentication or verification required / denied by policy |
| 5 / 6 | Asset not found / SSH connection failed |
| 7 | Pending verification, approval or confirmation. Track the task ID. |
| 8 / 9 | Task timeout / execution failed |

### Configuration and session reuse

Use `--config` to select a configuration other than `~/.jsa/config.yaml`. Use separate directories for different inventories because `assets.yaml` lives next to the configuration. The daemon can reuse connections. Inspect active sessions before disconnecting or stopping it.

<a id="security"></a>
## Security and risk warnings

- Use only authorized accounts and hosts. Processes under the same OS account can access its files, SSH agent and local IPC. Use a dedicated low-privilege account and only trusted agents.
- Stop on unexpected key changes. Verify the gateway key with an administrator. Check the host, account and full command before confirming any operation. Reject unexpected browser prompts.
- Keep secrets out of commands, scripts, logs and chats. Protect configuration, inventory exports and task data. Use `jsa auth logout` to sign out and `jsa daemon stop` to stop the local service. Never automatically retry a change with an unknown outcome.

Read the [security policy](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/SECURITY.md), [deployment checklist](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/validation/jumpserver-v3.md) and [platform notes](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/validation/platforms.md) before production use. Report security issues privately.

<a id="contribute"></a>
## Contributing

Build from the repository root with Go 1.26.7 or later. The distribution tests also need Node.js, npm, tar and platform shells.

```sh
go build ./cmd/jsa
go vet ./...
go test ./...
```

See the [contributing guide](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/CONTRIBUTING.md) for development and testing. For non-sensitive bugs, [open an issue](https://github.com/bovinphang/jumpserver-agent-cli/issues) with your version, platform and sanitized reproduction steps.

## Changelog

See the [changelog](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/CHANGELOG.md) and [release archives](https://github.com/bovinphang/jumpserver-agent-cli/releases).

## License

[MIT](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/LICENSE)
