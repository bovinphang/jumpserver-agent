# jsa 命令与参数验证报告

Windows PowerShell 本地开发版。Cobra 注册树共有 57 个公开命令和 1 个隐藏命令。58 个入口的帮助、未知选项及参数解析检查全部通过。7 个全局选项，合计 59 个局部选项注册位置（去重后 29 个，含内部选项）。帮助开关单独验证。

## 验证结论

- `go vet ./...`、Windows 构建、`go test -count=1 -v ./...` 通过。40 个顶层测试通过，默认跳过的真实环境测试单独执行通过。Node 安装测试 3 项通过。
- 真实环境仅对指定单台资产执行预设只读查询。系统、CPU、内存、磁盘、网络、服务、综合巡检和带服务的综合巡检共 8 组通过。综合结果分别包含 5 和 6 项。
- 全局程序已备份并更新，安装文件与本地构建 SHA-256 一致。已复核版本、命令数量、诊断、MCP 帮助和错误退出码。
- 没有未解决的已复现失败。测试按命令、参数和代表性组合覆盖，未穷举所有值。未在生产环境测试写操作、权限变更、真实 MFA、服务升级或多台服务器并发。未在其他操作系统加载补全脚本，未逐屏操作全部交互式向导。

## 发现与修复

| 现象 | 修复及验证 |
|---|---|
| 真实连续巡检首项成功，随后 HTTP 429 | 每次仅获取目标资产授权详情，核对 ID、地址、授权账号和 SSH 协议。保留实时核验，单独返回 API_RATE_LIMITED。模拟错账号拒绝并复测真实巡检。 |
| 未知子命令或帮助主题返回成功 | 统一返回参数错误及退出码 2，解析早期错误也保留 JSON 输出。 |
| MCP 服务帮助没有输出 | 区分帮助与标准输入输出协议，验证帮助及 SDK 握手。 |
| 超时按每次后台调用重置 | 同一命令共用截止时间，处理启动与通信超时。超时仅表示调用方停止等待，不能证明远端操作已取消。 |
| 纯文本选项未接入交互表单 | 初始化和信任确认接入纯文本模式，保留简化终端行为。 |
| 空任务 ID、空服务名、空白脚本或无效策略未及早拒绝 | 补充参数校验和错误码断言，避免误查全部任务。 |
| 初始化孤立资产选项和更新参数冲突 | 识别缺少网关或资产的输入，拒绝空布局和同时指定检查与强制更新。 |

## 覆盖清单

每行均验证命令帮助和未知选项。全局选项包括 `--config`、`--json`、`--verbose`、`--quiet`、`--non-interactive`、`--no-color`、`--timeout`。逐项检查参数类型解析，有位置参数校验器时测试最少参数数量及缺参。第三列是该命令或所在模块的场景证据，包含预期拒绝路径。内部 `--sync-only` 用于更新流程。

| 命令与位置参数 | 局部选项 | 场景 |
|---|---|---|
| `jsa assets add <ID>` | `--account`, `--address`, `--auth`, `--name`, `--route`, `--tags` | 临时清单增删改查、标签、导入导出与重复项 |
| `jsa assets edit <资产>` | `--account`, `--address`, `--auth`, `--name`, `--route`, `--tags` | 临时清单增删改查、标签、导入导出与重复项 |
| `jsa assets export <文件>` | — | 临时清单增删改查、标签、导入导出与重复项 |
| `jsa assets get <资产>` | — | 临时清单增删改查、标签、导入导出与重复项 |
| `jsa assets import <文件>` | — | 临时清单增删改查、标签、导入导出与重复项 |
| `jsa assets list` | — | 临时清单增删改查、标签、导入导出与重复项 |
| `jsa assets remove <资产>` | — | 临时清单增删改查、标签、导入导出与重复项 |
| `jsa assets search <关键词>` | — | 临时清单增删改查、标签、导入导出与重复项 |
| `jsa assets sync` | — | 无凭据拒绝，模拟 API 分页与账号映射 |
| `jsa auth login` | — | 非交互限制、模拟登录与注销、验证挑战 |
| `jsa auth logout` | — | 非交互限制、模拟登录与注销、验证挑战 |
| `jsa auth status` | — | 隔离后台登录状态 |
| `jsa auth verify <任务ID>` | — | 非交互限制、模拟登录与注销、验证挑战 |
| `jsa completion bash` | `--no-descriptions` | 生成补全脚本，含关闭描述选项 |
| `jsa completion fish` | `--no-descriptions` | 生成补全脚本，含关闭描述选项 |
| `jsa completion powershell` | `--no-descriptions` | 生成补全脚本，含关闭描述选项 |
| `jsa completion zsh` | `--no-descriptions` | 生成补全脚本，含关闭描述选项 |
| `jsa daemon restart` | — | 临时目录独立管道与后台生命周期 |
| `jsa daemon serve` | — | 隐藏入口，由集成测试子进程启动 |
| `jsa daemon start` | — | 临时目录独立管道与后台生命周期 |
| `jsa daemon status` | — | 临时目录独立管道与后台生命周期 |
| `jsa daemon stop` | — | 临时目录独立管道与后台生命周期 |
| `jsa doctor` | `--check-storage` | 配置、主机记录、存储兼容性及异常文件 |
| `jsa exec <资产>` | `--command`, `--script`, `--script-text`, `--sudo` | 模拟 SSH 授权执行、撤权、脚本与互斥参数 |
| `jsa help [command]` | — | 有效与未知主题、嵌套路径 |
| `jsa init` | `--account`, `--address`, `--auth`, `--gateway`, `--id`, `--known-hosts`, `--name`, `--org-id`, `--port`, `--ssh`, `--ssh-auth`, `--url`, `--username` | 临时网关参数、SSH 解析、端口互斥与错误配置 |
| `jsa inspect all <资产> [其他资产...]` | `--service` | 不带服务及指定 sshd 两种实测 |
| `jsa inspect cpu <资产> [其他资产...]` | — | 授权单资产只读实测 |
| `jsa inspect disk <资产> [其他资产...]` | — | 授权单资产只读实测 |
| `jsa inspect memory <资产> [其他资产...]` | — | 授权单资产只读实测 |
| `jsa inspect network <资产> [其他资产...]` | — | 授权单资产只读实测 |
| `jsa inspect service <资产> [其他资产...]` | `--service` | 指定 sshd 实测，拒绝无效服务名 |
| `jsa inspect system <资产> [其他资产...]` | — | 授权单资产只读实测 |
| `jsa mcp install` | `--agent`, `--apply`, `--client` | 四客户端临时配置，预览与应用 |
| `jsa mcp serve` | — | 本地 MCP 握手、工具列表与权限拒绝 |
| `jsa mcp status` | `--agent`, `--client` | 四客户端临时配置，预览与应用 |
| `jsa mcp uninstall` | `--agent`, `--apply`, `--client` | 四客户端临时配置，预览与应用 |
| `jsa policy get <资产>` | — | 临时策略、交互限制及模拟授权变更 |
| `jsa policy list` | — | 临时策略、交互限制及模拟授权变更 |
| `jsa policy reset <资产>` | — | 临时策略、交互限制及模拟授权变更 |
| `jsa policy set <资产> <readonly\|confirm\|full>` | — | 临时策略、交互限制及模拟授权变更 |
| `jsa schema` | — | 核对 57 个公开入口 |
| `jsa sessions connect <资产>` | — | 模拟连接、状态、复用、断开与失败路径 |
| `jsa sessions disconnect <资产>` | — | 模拟连接、状态、复用、断开与失败路径 |
| `jsa sessions list` | — | 模拟连接、状态、复用、断开与失败路径 |
| `jsa sessions status <资产>` | — | 模拟连接、状态、复用、断开与失败路径 |
| `jsa skills install` | `--agent`, `--apply`, `--client` | 四客户端临时目录与受管技能冲突处理 |
| `jsa skills list` | `--agent`, `--client` | 四客户端临时目录与受管技能冲突处理 |
| `jsa skills uninstall` | `--agent`, `--apply`, `--client` | 四客户端临时目录与受管技能冲突处理 |
| `jsa skills update` | `--agent`, `--apply`, `--client` | 四客户端临时目录与受管技能冲突处理 |
| `jsa ssh trust` | — | 非交互拒绝、模拟首次信任与公钥变化 |
| `jsa tasks cancel <任务ID>` | — | 隔离任务记录与结果、模拟取消和恢复 |
| `jsa tasks list` | — | 隔离任务记录与结果、模拟取消和恢复 |
| `jsa tasks logs <任务ID>` | — | 隔离任务记录与结果、模拟取消和恢复 |
| `jsa tasks resume <任务ID>` | — | 隔离任务记录与结果、模拟取消和恢复 |
| `jsa tasks status <任务ID>` | — | 隔离任务记录与结果、模拟取消和恢复 |
| `jsa update` | `--check`, `--force`, `--skills-layout`, `--sync-only` | 本地发布夹具、检查、强制更新、布局切换和回滚 |
| `jsa version` | — | 版本文本、JSON 与多余参数 |

## 回归入口

- `internal/cli/surface_test.go` 递归枚举命令树，并检查异常参数、输出以及四种客户端的配置操作。
- `internal/remote/api_test.go`、`internal/daemon/flow_test.go` 使用本机模拟服务验证权限与连接。
- `tests/integration/acceptance_test.go`、`tests/integration/update_test.go` 使用临时配置、模拟发布包与独立后台。
- `tests/integration/localreadonly_test.go` 仅在显式设置 JSA_TEST_ASSET_ID、JSA_TEST_ASSET_IP 和 JSA_TEST_BINARY 时启用。运行前核对资产地址，使用单资产临时配置及独立后台。仅指定可信的本地二进制文件。
