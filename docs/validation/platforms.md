# jsa 1.0.0-beta.1 平台验证记录

2026-12-23 在 Windows amd64 使用 Go 1.26.7、Node.js 24.15.0 和 npm 11.12.1 执行。候选包未签名、未公证、未发布。GoReleaser 未安装，本地使用 Go 原生构建命令和 tar 生成归档。GitHub Actions 尚未执行。

| 目标平台 | 编译与归档 | 原生运行 |
| --- | --- | --- |
| Windows amd64 | 通过 | 已验证三渠道安装、临时配置初始化、默认只读、命名管道、SQLite 和 MCP 子进程 |
| Windows arm64 | 通过 | 未验证 |
| Linux amd64、arm64 | 通过 | 未验证 |
| macOS amd64、arm64 | 通过 | 未验证 |

## 验证证据

- `go mod verify`、`go vet ./...`、`go build ./...`、`go test -count=1 ./...`、`go test -race -count=1 ./internal/...` 通过。格式检查未输出文件。旧版 Ruff、mypy 与 38 项 Python 测试通过，Python 测试使用 Git Bash。
- `TestAcceptance` 用隔离目录构建真实程序，验证初始化、无可信记录时拒绝连接、任务查询、MCP stdio 12 个工具、只读权限拒绝及不兼容资产格式。该测试不接触外部主机。
- `TestVerifiedDisk` 在本机模拟 SSH 服务，验证等待凭据、重复验证拒绝、恢复原任务并解析 62% 的样本。审批、登录及分页通过模拟服务验证，详见 [v3 验证范围](jumpserver-v3.md)。
- `TestPolicyRequiresUnchangedAsset` 验证授权期间目标变化会拒绝操作，重新登记不继承旧权限。`TestRecovery` 验证重启不重复调度。自定义命令输出不写入 SQLite，等待确认后的输出仅在当前后台内存保留最近四条。
- `node scripts/verify-release.js dist v1.0.0-beta.1` 和 `node scripts/smoke-release.js dist` 验证六份清单以及 Windows amd64 归档、PowerShell、npm 离线安装。安装回归测试另用测试程序检查损坏包和版本不匹配时旧程序仍可用。与打包并行时有一次 pwsh 子进程 CLR 内部错误，分开重跑全套通过。

## 仍需验证

- 在其余五种原生平台运行安装、进程隔离、密钥环、浏览器验证与 SSH Agent。使用专用测试环境核对 v3 版本、网关 SSH exec 支持、审批与令牌有效性。
- 四个 Agent 适配器目前只验证了临时配置目录与 MCP 协议，尚未在四款真实客户端中逐一验证。OpenClaw 仅支持标准 JSON。
- 候选版本暂不提供公开 npm 安装。正式发布前确认注册表权限、代码签名、公证和完整发布流程。旧版源码与测试已从当前工作树移除，可在 Git 历史中查阅（提交 `fdaf135`）。
