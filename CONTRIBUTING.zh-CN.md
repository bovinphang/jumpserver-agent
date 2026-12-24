# JumpServer Agent CLI 贡献指南

[English](CONTRIBUTING.md) · [项目说明](README.zh-CN.md) · [安全说明](SECURITY.md)

首次提交 PR 时，建议选一个能复现的问题，在本地运行 CLI，再用测试证明修复有效。也欢迎修正文档或补充平台测试结果。

[快速上手](#start) · [核心架构](#architecture) · [业务流程](#flows) · [测试与排错](#tests) · [Issue 与 PR](#pr) · [维护注意事项](#maintenance) · [版本发布](#release)

<a id="start"></a>
## 从源码运行

在 GitHub 上 Fork 仓库，将 YOUR_ACCOUNT 换成自己的用户名。准备 Git 和 [go.mod](go.mod) 要求的 Go 1.26.7 或更高版本。[CI](.github/workflows/ci.yml) 使用 Go 1.26.12。安装器和集成测试建议使用 Node.js 22，发布配置检查使用 GoReleaser v2。

```sh
git clone https://github.com/YOUR_ACCOUNT/jumpserver-agent-cli.git
cd jumpserver-agent-cli
git remote add upstream https://github.com/bovinphang/jumpserver-agent-cli.git
git switch -c fix/asset-sync
go mod download
go run ./cmd/jsa version
go run ./cmd/jsa --help
```

源码运行应输出 `jsa dev`。调试本地二进制时，执行 `go build -o build/jsa ./cmd/jsa` 和 `./build/jsa version`。PowerShell 下执行 `go build -o build/jsa.exe ./cmd/jsa` 和 `.\build\jsa.exe version`。指定路径可以避免误用全局安装的版本。

当前 CLI 使用 Go 实现。npm 用于分发二进制，`npm install` 会触发[安装脚本](scripts/install.js)。开发 Go 功能无需安装 npm 包或连接 JumpServer。

<a id="architecture"></a>
## 核心架构与模块职责

```mermaid
flowchart LR
  Main[cmd/jsa] --> CLI[internal/cli]
  CLI --> Config[internal/config]
  CLI --> Agent[internal/integration]
  CLI -->|IPC| Daemon[internal/daemon]
  Daemon --> Config
  Daemon --> Inspect[internal/inspect]
  Daemon --> Remote[internal/remote]
  Remote --> API[JumpServer HTTPS API]
  Remote --> SSH[SSH gateway]
```

- [main.go](cmd/jsa/main.go) 将中断上下文、版本和标准输出和错误流传给 `cli.Run`，再返回退出码。
- [cli](internal/cli) 负责 Cobra 命令、参数和输出。全局行为看 `root.go`，资产管理看 `inventory.go`，会话与任务看 `operations.go`。
- [config](internal/config/config.go) 加载 YAML 并定位关联文件。[integration](internal/integration) 管理技能和通过标准输入输出通信的 MCP 服务。诊断日志不能混入协议输出。
- [daemon](internal/daemon) 处理进程间通信、请求分派、交互提示和任务状态。修改请求时对照 `protocol.go` 与 `server.go`。本地通信使用私有 Unix 套接字或 Windows 命名管道。
- [inspect](internal/inspect/catalog.go) 定义巡检命令。[remote](internal/remote) 负责 API 访问、资产发现和 SSH 连接。密钥代理的平台差异分别放在 Unix 和 Windows 实现中。

<a id="flows"></a>
## 追踪关键业务流程

**守护进程生命周期**。[daemon.Call](internal/daemon/protocol.go) 先尝试连接本地进程。连接失败时，查询状态和停止操作不会启动新进程，其他请求会尝试启动守护进程并重新连接。调试时先用 `jsa daemon status` 查看状态，注意已运行的进程可能仍使用旧版本。

**加载配置**。从 `cli/root.go` 的 `--config` 跟到 `config.Load`。默认路径为 `~/.jsa/config.yaml`，`assets.yaml` 等关联文件与配置同目录。测试数据使用独立临时目录，避免覆盖个人资产清单。

**同步资产**。经授权完成 API 登录后，`jsa assets sync` 通过 `app.call` 发送同步请求。守护进程获取资产，按 ID 保留已有 API 绑定，为缺失的绑定生成新值，保留非 API 条目后写回清单。测试时应覆盖重复同步和混合来源的清单。

**会话与任务**。`jsa sessions list` 查询活动会话。调试任务时，从 `daemon.Call` 追踪到 [server.go](internal/daemon/server.go) 和 [state.go](internal/daemon/state.go)。会话描述连接，任务 ID 用于在验证和状态查询之间追踪同一次操作。

```mermaid
flowchart TD
  A[CLI] --> B[daemon.Call]
  B --> C{是否需要验证}
  C -->|是| D[保留任务 ID]
  D --> E[在本机完成验证]
  E --> F[tasks status]
  C -->|否| G[返回结果或错误]
```

遇到退出码 7 时保留任务 ID，按本机提示完成验证，或在可信终端执行 `jsa auth verify TASK_ID`，再用 `jsa tasks status TASK_ID` 查询。连接中断或结果未知时，禁止自动重试变更。

<a id="tests"></a>
## 测试与排错

在仓库根目录运行以下检查。`gofmt -l` 应无输出。使用 `gofmt -w` 时只指定本次修改的 Go 文件。

```sh
gofmt -l cmd internal tests
go vet ./...
go test ./cmd/... ./internal/...
goreleaser check
go test -v -count=1 ./tests/integration/...
npm test
```

前四项对应 [CI](.github/workflows/ci.yml)。[集成测试](.github/workflows/integration.yml) 使用本地测试数据验证功能与打包，无需真实 JumpServer。`npm test` 仅覆盖安装器。首次下载工具和依赖可能需要联网。

- 守护进程测试失败时运行 `go test -v -count=1 ./internal/daemon`，用 `-run TestName` 缩小范围，对照请求、返回码和持久化状态。使用虚构数据。
- Windows 下大量未修改文件被列出时，用 `git ls-files --eol cmd internal tests` 检查换行符，先与 LF 检出副本比对再调整格式。
- 离线安装失败时，将 `JSA_RELEASE_DIR` 指向包含六个归档和 `checksums.txt` 的绝对目录，核对系统与架构。不要跳过校验。

<a id="pr"></a>
## Issue 与 PR

先搜索现有 Issue。报告缺陷时附版本或提交、系统、架构、脱敏后的最小复现步骤、预期与实际结果、退出码。建议新功能时说明使用场景、命令示例与兼容性影响。漏洞按 [SECURITY.md](SECURITY.md) 私下报告。

1. 每次聚焦一个问题。使用 `feature/`、`fix/` 或 `refactor/` 分支。遵循现有 Go 包边界，传递上下文并显式处理错误。在受影响的包中添加回归测试。
2. 只暂存相关文件，用 `git diff --staged` 审查，提交前运行相应检查。遵循 Conventional Commits，例如 `fix(daemon): 同步时保留资产绑定`。
3. 执行 `git push -u origin HEAD`，向上游默认分支发起 PR。根据评审意见修改或解释原因，重新运行相关测试。

**PR 自检清单**

- [ ] 关联已有 Issue，说明修改前后的行为。
- [ ] 列出执行过的检查、覆盖平台与未验证项。
- [ ] 同步相关示例和双语文档。移除密钥、真实资产标识、验证链接和本地数据库。

<a id="maintenance"></a>
## 维护注意事项

- 修改 CLI 时对照帮助文本、JSON 字段、退出码与 MCP 行为。修改存储时，用旧版测试数据验证读取，并说明备份和降级限制。
- 保留新资产默认只读和 confirm 模式逐次确认机制。同一系统账号下的进程共享本机通信权限。禁止记录凭据，任务数据库不得持久化自定义命令正文或输出。
- 升级依赖时一起审查 `go.mod` 和 `go.sum`。查看[安全检查](.github/workflows/security.yml)，修改本地通信、SSH 密钥代理或归档命名后重新验证受影响平台。

<a id="release"></a>
## 维护者发布流程

普通 PR 无需创建标签。发布前同时核对[发布说明](docs/release.md)、[候选工作流](.github/workflows/release.yml)和[正式发布工作流](.github/workflows/publish-v1.yml)。

1. **准备**。确认授权、提交、标签、`package.json` 版本、双语变更日志、CI 和安全检查结果。在干净的检出目录执行 `goreleaser check` 和 `goreleaser release --snapshot --skip=publish`。快照不可用于 npm 正式发布。
2. **验证候选包**。手动触发或推送 `v*` 标签会启动候选工作流。核对[归档校验](scripts/verify-release.js)、npm 打包和[试安装](scripts/smoke-release.js)，覆盖 Linux、macOS、Windows 的 amd64 与 arm64。缺少原生运行结果的平台标为未验证。
3. **推送前核对发布条件**。当前只有推送 `v1.0.1` 才会在试安装通过后调用 GitHub 发布流程。新版本需复核两个工作流中的版本限制。标签移动或校验值不符时立即停止。披露未签名状态，核对草稿附件，发布后重新下载验证。
4. **单独发布 npm**。GitHub 发布复核并获得授权后，使用已验证的 tgz。beta/rc 使用 `next`，稳定版使用 `latest`。失败时仅重试同一份已核验的包，不重新构建或覆盖已有版本。
