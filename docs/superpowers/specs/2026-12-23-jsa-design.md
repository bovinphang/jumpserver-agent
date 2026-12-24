# JumpServer Agent CLI 1.0 设计

2026-12-23 · 设计评审稿 · [规划记录](https://chatgpt.com/space/page_d49591d106288191aeaaa3bb86d4ec06)

## 1. 用户目标和边界

普通用户在 Windows、macOS 或 Linux 安装一个 Go 程序，无需 Python、Go 编译器或源码。用户通过 JumpServer 连接获授权的 Linux 资产。AI Agent 通过 CLI、Skills 或 MCP 复用同一套权限和任务规则。

沿用 `jsa` 名称，重新设计命令、配置和工具协议。首版不支持 Python 版脚本、配置、凭据或任务迁移。导入仅识别新版格式。首版聚焦 JumpServer v3，不扩展为通用 SSH 客户端或插件框架。

### 首次巡检

1. 用户安装后运行 `jsa init`。向导提供 API 自动发现、粘贴 SSH 命令、手动登记和新版配置导入四种选择。手动登记无需 API 登录。
2. 向导仅解析连接参数，不执行粘贴的命令。用户确认网关、可信公钥、资产地址及账号。缺少可信记录时指引用户向管理员核实。
3. `jsa assets list` 列出可用资产。重名时要求按唯一标识选择，禁止自动选中第一项。
4. `jsa inspect disk production-01` 自动建立或复用连接，核验目标身份后查询磁盘用量。等待审批时返回任务编号，用户可退出终端。
5. `jsa tasks status <任务编号> --json` 查询原任务。多资产巡检逐台报告成功、失败及等待状态，汇总时不把未完成资产视为正常。

## 2. 进程、模块和数据流

参考 lark-cli 的命令注册、共享 Skill 和原生程序分发方式。Cobra 负责参数解析，Huh 提供终端向导，官方 Go MCP SDK 提供 stdio 服务。一个可执行文件承担命令、MCP 和按需启动的后台进程三种角色。

| 位置 | 职责 |
| --- | --- |
| `cmd/jsa`、`internal/cli`、`internal/mcp` | 程序入口、命令与 MCP 适配，调用相同业务接口 |
| `internal/app`、`policy`、`inspect` | 编排用例、统一授权、定义预设查询及参数约束 |
| `internal/auth`、`credential`、`assets`、`jumpserver` | 认证、系统凭据、资产登记、标准库 HTTP 客户端 |
| `internal/daemon`、`ipc`、`sessions`、`tasks`、`ssh` | 本机通信、任务状态、Go SSH 连接与系统 ssh-agent |
| `internal/config`、`storage`、`output`、`schema`、`skills` | 配置、SQLite、结果格式、命令描述、技能安装 |
| `skills/`、`packaging/npm/`、`scripts/`、`tests/` | 技能源文件、npm 启动器、安装脚本、集成与端到端测试 |

表中省略前缀的 Go 包均位于 `internal/`。CLI 和 MCP 将请求交给应用层。涉及远程执行时，后台进程通过 Windows 命名管道或 Unix 套接字接收请求，核验本机用户、资产、账号、任务归属和当前权限后执行。连接不得跨用户、服务实例或资产账号复用。Skills 只描述操作流程，没有独立执行权限。

## 3. 命令与输出契约

| 命令组 | 操作 |
| --- | --- |
| 根命令 | `init doctor version schema completion exec` |
| `auth` | `login logout status verify` |
| `assets` | `list search get add edit remove sync import export` |
| `sessions` | `list connect disconnect status` |
| `inspect` | `system cpu memory disk network service all` |
| `policy` | `list get set reset` |
| `tasks` | `list status cancel resume logs` |
| `skills` | `list install update uninstall` |
| `mcp` | `serve install uninstall status` |
| `daemon` | `start stop restart status` |

`assets remove` 仅移除本地登记。默认输出人类可读表格。支持 `--json`、`--quiet`、`--verbose`、`--config`、`--timeout`、`--no-color`、`--non-interactive`、`--help`。非交互调用不得等待标准输入。JSON 模式标准输出仅写一个结果，脱敏诊断写入标准错误。MCP stdio 的标准输出专用于协议消息。

示例为一次尚未完成的请求。调用者依据稳定字段判断下一步，不解析本地化文案。

```json
{"ok":false,"status":"pending","code":"MFA_REQUIRED","message":"请在本机完成身份验证","meta":{"task_id":"task_002","retryable":false,"next_action":"wait_for_verification"}}
```

成功返回 `ok: true`、`status: ok`、`data` 和 `meta`。失败返回 `ok: false`、`status: error`、稳定的 `code`、可读的 `message` 和 `meta`。等待使用 `pending`，通过原任务编号跟踪。MCP 共用业务码，CLI 退出码不作为 MCP 进程退出指令。

| 退出码 | 含义 | 示例 |
| --- | --- | --- |
| 0 | 成功 | OK |
| 1 | 内部异常 | INTERNAL_ERROR |
| 2 | 参数或配置 | INVALID_CONFIG |
| 3 | 认证 | AUTH_EXPIRED |
| 4 | 权限拒绝 | POLICY_DENIED |
| 5 | 资产 | ASSET_NOT_FOUND |
| 6 | 连接 | SSH_CONNECT_FAILED |
| 7 | 等待人工操作 | MFA_REQUIRED、APPROVAL_PENDING |
| 8 | 超时 | TASK_TIMEOUT |
| 9 | 远程执行失败 | EXEC_FAILED |

## 4. 配置、身份和授权

用户目录 `~/.jsa/` 包含 `config.yaml`、`assets.yaml`、`known_hosts`、`jsa.db`、`logs/`、`runtime/`。YAML 使用版本 1。全局配置保存服务地址、网关、认证方式、超时、并发、输出和日志选项。资产文件保存名称、地址、账号、认证方式和标签。SQLite 保存任务、会话元数据和资产缓存。缓存不代表持续授权。

建议默认连接超时 30 秒，会话空闲 10 分钟，后台空闲 60 秒，审批等待上限 30 分钟，并发 5，日志保留 7 天。服务端到期或撤权优先。以上为可调初值，需经测试校准。

- API 支持 Access Key、账号密码换取短期 Token、手动输入 Token。过期提示重新认证，不自动切换身份。
- SSH 支持公钥、路由用户名与密码、手动临时连接令牌，也可通过 API 申请连接令牌。API 登录不替代 SSH 验证。
- 长期密钥和 API Token 按服务实例及用户绑定到系统安全存储。不可用时仅驻留内存。私钥由 ssh-agent 使用，密码、验证码及临时连接令牌不落盘。日志、配置导出和 Agent 响应不得包含凭据。
- 网关公钥缺失或变化、目标地址或账号不符时停止连接。用户通过可信渠道核验后再继续。

| 本地策略 | 允许范围 |
| --- | --- |
| `readonly` | 所有新增、导入和发现的资产默认使用。仅允许预设系统、CPU、内存、磁盘、网络统计、指定服务状态查询 |
| `confirm` | 预设查询直接执行，自定义命令、脚本及提权逐次由用户确认 |
| `full` | 在服务端授权范围内免常规本地确认。跨人工等待恢复的变更仍需确认 |

所有操作受服务端权限约束。巡检参数按预设类型校验，服务名称不得被解释为任意命令。禁止通过导入、非交互参数或 MCP 提升权限。权限变更需要可信的用户交互。若 Agent 与用户共享操作系统账号，仅靠隐藏工具无法隔离同账号的任意文件或命令访问，部署文档需说明这一信任边界。

## 5. MFA、审批与任务恢复

手动 CLI 使用终端验证。Agent 发起的验证由本机浏览器接手，验证页面仅监听回环地址，关联一次性、短时有效的任务上下文。无浏览器时用户在同机独立终端执行 `jsa auth verify`。验证码不经过 Agent。

| 状态 | 行为 |
| --- | --- |
| `pending_mfa`、`pending_approval` | 返回任务编号，后台保持运行。其他资产可继续处理 |
| `pending_confirmation` | 变更操作需要用户确认。确认前再次展示目标、操作内容和权限范围，拒绝时停止 |
| `running` | 校验当前授权和目标身份后执行。等待结束仅自动恢复未执行的只读查询 |
| `completed` | 按任务编号返回结果，重复查询不触发第二次执行 |
| `failed`、`expired`、`cancelled` | 停止调度并给出原因。拒绝、执行结果未知或身份不符时禁止自动重试 |

变更操作等待结束后必须经用户重新确认。取消不保证撤销已发生的远程操作。进程重启后将无法确认结果的任务标记为中断并提示核实，不重放。电脑重启后重新验证。无活跃会话或运行、等待任务时开始后台空闲倒计时。

## 6. Agent 接入

内嵌 `jsa-shared`、`jsa-auth`、`jsa-assets`、`jsa-inspect`、`jsa-exec`、`jsa-tasks`。共享技能定义身份、权限、结果与等待规则。计划验证 Codex、Claude Code、Cursor、OpenClaw 的安装路径和能力。安装前预览差异，重复安装不产生重复项，卸载仅移除本工具管理的配置。

MCP 工具统一添加 `jsa_` 前缀。首版开放 `auth_status`、`assets_list`、`assets_search`、`assets_get`、`inspect`、`sessions_list`、`sessions_connect`、`sessions_disconnect`、`exec`、`tasks_list`、`tasks_status`、`tasks_cancel`。不开放密码或验证码录入、凭据导出、权限提升、可信公钥及全局安全配置修改。

## 7. 分发与版本

三种渠道共用 GoReleaser 构建的 Windows、macOS、Linux 各 amd64 和 arm64 共六份产物。Windows 使用 zip，其他系统使用 tar.gz，附 SHA-256 清单、安装说明和更新日志。

- npm 启动器匹配平台及自身版本，使用包内校验清单验证下载。包名暂定 `jumpserver-agent-cli`，需确认可用性与发布权限。
- PowerShell 和 Shell 脚本支持稳定版及指定版本，默认安装到 Windows 的 `%LOCALAPPDATA%\Programs\jsa` 或其他系统的 `~/.local/bin`。检查 PATH 并提示运行诊断。
- GitHub Releases 提供直接下载和离线部署。升级沿用安装渠道，保留 Go 版配置。下载或校验失败保留原程序，降级前检查数据格式。

版本依次为 `v1.0.0-beta.1`、`v1.0.0-rc.1`、`v1.0.0`。预发布使用 npm 的 `next`，稳定版使用 `latest`。GitHub Actions 分离 CI、集成测试、安全检查和发布工作流。校验标签与提交，构建候选包，按实际证书完成签名与公证，再校验最终产物、草稿附件和安装体验。先发布 GitHub Releases，再发布 npm。失败重试复用已验证产物，不覆盖已发布版本。当前设计不包含对外发布授权。

## 8. 实施阶段与验收

| 阶段 | 可验证结果 |
| --- | --- |
| 0 技术验证 | 对照目标实例的 API 文档验证资产分页、令牌、MFA、审批状态和权限差异，验证三平台 SSH、SQLite 与凭据存储 |
| 1 工程基础 | 干净环境可初始化、手动登记和执行首次只读磁盘查询，检查 JSON、日志和错误码 |
| 2 认证与资产 | 三种 API 登录、四种资产来源和各 SSH 认证路径通过，目标身份错误时停止 |
| 3 权限与执行 | 六类预设查询和三级权限通过矩阵测试，拒绝越权、非法参数和非交互提权 |
| 4 后台与任务 | 多资产并发、会话隔离、关闭终端后等待、只读恢复一次、超时退出和重启不重放 |
| 5 Agent | CLI 与 MCP 结果一致，技能安装可重复，卸载保留原配置，输出无凭据 |
| 6 分发 | 六份产物验证可运行，三种渠道完成安装和升级，损坏包不覆盖原程序 |
| 7 发布准备 | 中英文快速入门和端到端流程通过，记录真实平台与客户端测试证据、签名条件及剩余限制 |

## 9. 证据与未验证依赖

设计参考 [JumpServer v3 REST API](https://docs.fit2cloud.com/jumpserver/v3/dev/rest_api)、[个人认证设置](https://docs.fit2cloud.com/jumpserver/v3/guide/user/personal_information/authentication_settings) 和 [v3.10.12 连接令牌实现](https://github.com/jumpserver/jumpserver/blob/v3.10.12/apps/authentication/api/connection_token.py)。具体接口与权限以目标实例的 `/api/docs/` 和授权测试结果为准。服务端不支持自动查询审批结果时，明确提示人工核实，禁止推断已经获批。

参考仓库为本地 lark-cli 的 `cmd/`、`errs/ERROR_CONTRACT.md`、`skills/lark-shared/`、`scripts/install.js`、`.goreleaser.yml` 与发布工作流。现有仓库的 Python 测试仅验证旧版基线，不能替代上述 Go 版验收。
