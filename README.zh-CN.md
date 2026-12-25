# JumpServer Agent CLI

[![MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/LICENSE)
[![Go](https://img.shields.io/badge/Go-%3E%3D1.26.7-00ADD8.svg)](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/go.mod)
[![npm](https://img.shields.io/npm/v/@bovinphang/jumpserver-agent-cli.svg)](https://www.npmjs.com/package/@bovinphang/jumpserver-agent-cli)

[English](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/README.md) · [简体中文](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/README.zh-CN.md)

**在终端或可信 AI Agent 中，通过 JumpServer 巡检已获授权的 Linux 主机。** `jsa` 是独立社区开发的命令行工具。你可以从只读巡检开始，对比多台主机的状态，跟踪等待中的任务，无需把凭据发到对话里。

[安装](#install) · [AI Agent](#agents) · [技能](#skills) · [MCP](#mcp) · [认证与权限](#access) · [命令](#commands) · [运维场景](#examples) · [进阶用法](#automation) · [安全](#security) · [贡献](#contribute)

## 为什么选择 jsa？

- **直接回答运维问题。** 用预设查询找出快满的文件系统，或比较多台主机的负载。新资产默认为 `readonly`。
- **终端与 Agent 共用权限规则。** 可以直接使用 CLI，为 Agent 安装六项技能，或通过 MCP 调用工具。
- **跟踪同一次操作。** 遇到验证或审批时，保留任务 ID 查询进度，避免重复提交。

## 功能一览

| 功能 | 用途 | 命令入口 |
| --- | --- | --- |
| 资产清单 | 登记、导入、搜索或同步授权资产 | `jsa assets` |
| 只读巡检 | 查询系统、CPU、内存、磁盘、网络和 systemd 服务 | `jsa inspect` |
| 访问控制 | 检查 API 身份，逐资产管理权限 | `jsa auth`、`jsa policy` |
| 远程操作 | 复用 SSH 连接，提交已授权的命令或脚本 | `jsa sessions`、`jsa exec` |
| 任务跟踪 | 查状态、读日志、取消等待中的任务 | `jsa tasks` |
| 工具集成 | 配置客户端，以 JSON 查看命令 | `jsa skills`、`jsa mcp`、`jsa schema` |

## 系统架构

```mermaid
flowchart LR
  T[终端] --> C[jsa CLI]
  A[AI 助手] -->|Skills| C
  A -->|stdio| M[jsa mcp serve]
  M --> C
  C -->|本机进程间通信| D[用户守护进程]
  D -->|HTTPS| API[JumpServer API]
  D -->|SSH| G[JumpServer 网关]
  G --> H[授权 Linux 主机]
```

资产自动发现走 HTTPS API，巡检通过 SSH 网关执行。本地守护进程通过私有 Unix 套接字或 Windows 命名管道接收请求，管理连接和任务。API 身份与 SSH 身份相互独立。

<a id="install"></a>
## 安装与快速开始

**客户端**支持 Windows、macOS、Linux 的 amd64（Intel/AMD x64）和 arm64（含 Apple Silicon）。**目标主机**需为 Linux，具备固定 IP 和账号、POSIX shell、`hostname -I`、`id` 等系统工具。网关须支持 SSH exec，不支持登录后通过交互菜单选择资产。

### 通过 npm 安装

从 1.0.3 起，使用 Node.js 20+ 并启用 npm 可选依赖。npm 自动安装对应平台的原生程序，无需连接 GitHub。若缺少平台包，请在安装命令中加上 `--include=optional`。

```sh
npm install -g @bovinphang/jumpserver-agent-cli
jsa version
```

### 直接下载二进制

从 [Releases](https://github.com/bovinphang/jumpserver-agent-cli/releases) 选择对应平台的归档，解压前用可信来源的 `checksums.txt` 核对 SHA-256。1.0.1 未签名或公证。Windows 运行 `.\jsa.exe version`，macOS/Linux 运行 `./jsa version`，再将程序目录加入 `PATH`。无需另装语言运行时。

<details>
<summary>离线安装与升级</summary>

在可信源码目录中，将同一版本的六个归档及 `checksums.txt` 放入 `dist/`，选择对应平台的安装脚本。以下以 1.0.1 为例。

```powershell
$env:JSA_RELEASE_DIR = (Resolve-Path .\dist).Path
pwsh -File .\scripts\install.ps1 -Version 1.0.1
```

```sh
export JSA_RELEASE_DIR="$PWD/dist"
sh scripts/install.sh 1.0.1
```

升级前运行 `jsa daemon stop` 并备份配置，沿用原安装渠道。参阅[发布指南](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/release.md)。

</details>

### 完成首次只读巡检

1. 交互式 `jsa init` 自动检查 SSH 网关。请通过管理员或可信控制台核对完整的 SHA-256 主机指纹再确认保存。跳过不影响 API 同步，已有用户可运行 `jsa ssh trust` 单独补配。公钥冲突时停止 SSH 连接并联系管理员核实。`jsa doctor` 离线检查文件及网关记录，实际连接时再验证公钥。也可将管理员提供的 OpenSSH 网关记录保存到 `~/.jsa/known_hosts` 或在向导中指定文件。非标准端口使用 `[主机]:端口`。使用公钥认证时，先将私钥加载到本机 `ssh-agent`。
2. 运行 `jsa init`，选择 API 自动发现、手动登记、导入版本 1 YAML 或粘贴限定格式的 SSH 命令（`ssh [-p 端口] 路由用户@网关`）。向导只解析命令，不执行原文。旧版 JSON 配置无法直接导入。
3. 检查配置并列出资产。核对地址与账号后，将本文的 `production-01` 替换为清单中的唯一 ID。

```sh
jsa doctor
jsa assets list
jsa inspect disk production-01
```

如提示等待验证，请按[任务处理流程](#pending)继续。

### 更新 CLI 和技能

从 1.1.0 起可使用更新命令。旧版用户请先通过原安装渠道升级。例如，全局 npm 用户可运行 `npm install -g @bovinphang/jumpserver-agent-cli@latest`。

```sh
jsa update --check --json
jsa update
jsa update --skills-layout suite
jsa update --skills-layout separate
```

全局 npm/pnpm 安装沿用原包管理器，独立程序从 GitHub Release 获取稳定版并校验 SHA-256。只更新已安装的受管技能，默认保留每个客户端的布局。检查模式不会写文件，不能指定布局。

遇到本地修改时，先检查冲突路径。确认要覆盖后运行 `jsa update --force`，这会重新安装最新版，并在覆盖前备份修改过的受管技能。部分客户端失败会返回非零退出码，修复后重新运行原命令。详见[升级与恢复](docs/release.md)。

<a id="agents"></a>
## AI Agent 快速开始

先由本人完成 `jsa init`，验证一次只读巡检。能运行终端命令的 Agent 可使用 Skills，需要结构化工具调用的客户端可接入 MCP。同一请求只走一个入口，避免重复执行。

配置适配器支持 `codex`、`claude`、`cursor` 和 `openclaw`。将下文的 `codex` 换成对应客户端 ID。先预览路径，确认改动后再运行带 `--apply` 的命令，并在目标客户端验证。

<a id="skills"></a>
## Agent Skills

启用[六项内置技能](https://github.com/bovinphang/jumpserver-agent-cli/tree/main/skills)前，请停用此前安装的 `jumpserver-agent` 技能。

```sh
jsa skills list
jsa skills install --client codex
jsa skills install --client codex --apply
```

| 技能 | 用途 |
| --- | --- |
| `jsa-shared` | 通用身份核验、授权与等待规则 |
| `jsa-assets` | 查找资产并核实会话 |
| `jsa-auth` | 检查登录状态，交由本人验证 |
| `jsa-inspect` | 执行预设只读巡检 |
| `jsa-exec` | 提交已授权的命令或脚本 |
| `jsa-tasks` | 查询或取消等待中的任务 |

<a id="mcp"></a>
## MCP 集成

```sh
jsa mcp install --client codex
jsa mcp install --client codex --apply
jsa mcp status --client codex
```

手动配置时，将以下 stdio 服务项放入客户端要求的配置结构。确保客户端能在 `PATH` 中找到 `jsa`。重新加载后检查工具列表中是否有 `jsa_assets_search` 和 `jsa_inspect`。

```json
{
  "command": "jsa",
  "args": ["mcp", "serve"]
}
```

移除集成时，先用 `jsa skills uninstall --client codex` 或 `jsa mcp uninstall --client codex` 预览，确认后加上 `--apply` 再执行。

<a id="access"></a>
## 身份认证与权限管理

交互式 `jsa init` 在输入 API 凭据前检查 HTTPS 证书。遇到未知签发机构或地址不匹配时，请通过独立渠道向管理员核对完整的 SHA-256 证书指纹，无法核实时请选择取消。确认后，当前服务使用 `server.tls_sha256` 固定该证书，替代系统对签发机构和主机名的验证。证书更换后连接将被阻止，请重新核实并更新该字段（64 位大写十六进制，无分隔符），再运行 `jsa init` 重启后台。

API 资产只有一个授权账号时，`jsa assets get` 和 `jsa inspect disk` 可直接使用资产 UUID。多个账号时，先运行 `jsa assets search <UUID>`，再使用完整的 `UUID:账号名称`。名称含空格时请用引号包裹完整 ID。

API 自动发现使用 HTTPS，可选择 Access Key、账号密码换取短期 Token 或已有 Token。请在本人终端登录。同步时会更新 API 资产并保留手动登记的条目。只使用手动登记的 SSH 资产可跳过这一步。

```sh
jsa auth status
jsa auth login
jsa assets sync
```

| 策略 | 本机行为 |
| --- | --- |
| `readonly` | 默认模式。主机上仅允许预设巡检。 |
| `confirm` | 本人逐次确认自定义操作。 |
| `full` | 授权范围内免常规本机确认，风险较高。 |

仅本人在可信交互终端调整策略。例如，`jsa policy set production-01 confirm` 启用逐次确认，`jsa policy reset production-01` 恢复只读。所有模式仍受 JumpServer 权限限制。变更在等待验证后仍需确认。

<a id="pending"></a>
## 业务流程与等待中的任务

```mermaid
flowchart TD
  A[核对资产 ID 与账号] --> B{策略允许请求吗}
  B -->|否| X[停止并检查权限]
  B -->|是| C{请求状态}
  C -->|就绪| D[执行巡检]
  C -->|等待验证| E[本人在本机验证]
  C -->|等待审批| F[等待审批结果]
  E --> G[按原任务 ID 查状态]
  F --> G
  D --> H[查看结果或错误]
  G --> H
```

只读巡检返回退出码 **7** 时，请求仍在等待处理。保留 JSON 结果中的 `meta.task_id`，用它替换下文的 `TASK_ID`。

- **等待验证**：按终端提示操作，MCP 调用可在本机浏览器接手。无浏览器时，在同一系统账号的可信终端运行 `jsa auth verify TASK_ID`。
- **等待审批**：可以关闭终端。缺少可信查询地址时，直接到 JumpServer 核实。
- **结果未知**：先查询原任务并核实远端状态，再决定下一步。取消任务无法撤销已经执行的操作。

```sh
jsa tasks list
jsa tasks status TASK_ID --json
```

<a id="commands"></a>
## 命令速查

用 `jsa --help` 查看命令分组，用 `jsa inspect --help` 查看组内命令。运行前替换示例 ID。

| 目标 | 命令示例 |
| --- | --- |
| 检查网关配置 | `jsa doctor` |
| 搜索资产并核实详情 | `jsa assets search production` · `jsa assets get production-01` |
| 列出连接或断开指定连接 | `jsa sessions list` · `jsa sessions disconnect production-01` |
| 检查内存 | `jsa inspect memory production-01` |
| 在策略允许时执行自定义命令 | `jsa exec production-01 --command "uptime"` |
| 查看任务日志 | `jsa tasks logs TASK_ID` |
| 查看本地守护进程状态 | `jsa daemon status` |

<a id="examples"></a>
## 典型运维场景

### 排查磁盘空间

```sh
jsa inspect disk production-01 --json
```

按挂载点比较 `usage_percent` 和 `available_kib`。根分区空间充足时，数据卷仍可能已满。该查询不会删除文件。

### 对比多台主机的负载

```sh
jsa inspect cpu production-01 production-02 --json
```

结合在线处理器数量比较平均负载。平均负载不能当作 CPU 使用率。排序前先确认每台主机都返回了结果。

### 结合主机状态检查服务

```sh
jsa inspect service production-01 --service nginx.service
jsa inspect all production-01 --service nginx.service --json
```

第一条查询 systemd 单元状态，第二条同时检查系统、CPU、内存、磁盘和网络。无需检查服务时，省略 `--service` 即可进行常规综合巡检。

## AI 对话示例

*以下对话和数据均为模拟示例，未查询真实资产。*

> **你**：只读检查 production-01 的磁盘，列出使用率超过 85% 的挂载点。
>
> **助手**：`/data` 使用率为 92%，根分区为 54%。只有 `/data` 超过阈值。本次仅执行磁盘巡检，未做变更。

> **你**：检查 production-02 上的 nginx.service。
>
> **助手**：请求正在等待验证。请在本机按提示操作，验证链接和验证码都不要发到对话里。完成后我可以查询原任务。
>
> **你**：已完成，请查询原任务。
>
> **助手**：任务已完成，systemd 返回 `active` / `running`。没有重复提交巡检。

<a id="automation"></a>
## 进阶用法

### JSON 与退出码

```sh
jsa schema --json
jsa inspect disk production-01 --json --non-interactive --timeout 30s
```

`--json` 输出单个结果对象。先检查 `ok`、`status` 和 `code`。根据操作结果，`data` 提供数据，`message` 说明错误，`meta` 提供任务 ID 等上下文。`--non-interactive` 禁止终端交互。`--timeout` 限制本次调用的等待时间，无法证明远端操作已停止。

| 退出码 | 含义 |
| --- | --- |
| 0 | 成功 |
| 1 / 2 | 其他错误 / 配置无效 |
| 3 / 4 | 需要认证或验证 / 策略拒绝 |
| 5 / 6 | 资产不存在 / SSH 连接失败 |
| 7 | 等待验证、审批或确认，按任务 ID 跟踪 |
| 8 / 9 | 任务超时 / 执行失败 |

### 配置与会话复用

使用 `--config` 指定默认 `~/.jsa/config.yaml` 以外的配置。`assets.yaml` 与配置文件位于同一目录，不同资产清单应使用独立目录。守护进程可复用连接，断开连接或停止进程前先检查活动会话。

<a id="security"></a>
## 安全与风险提示

- 仅操作已授权的账号和主机。同一系统账号下的进程可访问该账号的文件、SSH 密钥代理和本机通信接口。请使用独立低权限账号，只接入可信 Agent。
- 网关公钥意外变化时停止连接，向管理员核实。确认操作前检查主机、账号及完整命令，拒绝意外的浏览器提示。
- 凭据不得出现在命令、脚本、日志或对话中。妥善保护配置、资产导出和任务数据。用 `jsa auth logout` 注销，用 `jsa daemon stop` 停止本地服务。结果未知时禁止自动重试变更。

生产使用前请阅读[安全说明](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/SECURITY.md)、[部署验证清单](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/validation/jumpserver-v3.md)和[平台记录](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/validation/platforms.md)。安全问题请私下报告。

<a id="contribute"></a>
## 参与贡献

在仓库根目录使用 Go 1.26.7 或更高版本构建。分发测试还需要 Node.js、npm、tar 和对应平台的脚本解释器。

```sh
go build ./cmd/jsa
go vet ./...
go test ./...
```

开发与测试流程参见[贡献指南](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/CONTRIBUTING.zh-CN.md)。普通缺陷可[提交 Issue](https://github.com/bovinphang/jumpserver-agent-cli/issues)，请附版本、平台与脱敏后的复现步骤。

## 更新日志

参阅[更新日志](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/CHANGELOG.zh-CN.md)和[发布归档](https://github.com/bovinphang/jumpserver-agent-cli/releases)。

## 开源协议

[MIT](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/LICENSE)
