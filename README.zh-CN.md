# JumpServer Agent CLI

[English](README.md) · [安全说明](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/SECURITY.md) · [安装和发布](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/release.md)

`jsa` 是面向用户和可信 AI Agent 的独立社区工具。通过 JumpServer 连接获授权的 Linux 主机，默认只允许预设巡检。1.0.1 未签名，安装时按 SHA-256 校验归档。

## 安装

Node.js 20+ · curl · tar

```sh
npm install -g @bovinphang/jumpserver-agent-cli
jsa version
jsa doctor
```

在 Windows、macOS 或 Linux 选择匹配 CPU 的归档。Intel 和 AMD 64 位使用 amd64，Apple Silicon 和其他 ARM64 设备使用 arm64。核对可信的 `checksums.txt` 后解压到用户目录，把程序目录加入 PATH。Windows 可在解压目录直接运行 `.\jsa.exe version`，其他系统使用 `./jsa version`。无需 Python 或 Go。

拿到整套本地候选文件时，也可以用以下方式安装。脚本默认安装到当前用户目录，路径有空格时保留引号。请用可信来源的脚本和候选文件。

```powershell
$env:JSA_RELEASE_DIR = (Resolve-Path .\dist).Path
pwsh -File .\scripts\install.ps1 -Version 1.0.1
```

```sh
export JSA_RELEASE_DIR="$PWD/dist"
sh scripts/install.sh 1.0.1
```

已设好上述环境变量且有 Node.js 20+ 的用户，也可运行 `npm install -g ./dist/bovinphang-jumpserver-agent-cli-1.0.1.tgz`。npm 和脚本使用同一批原生程序。升级前停止后台并备份自己的配置。

## 第一次连接

1. 请管理员提供经过核验的 OpenSSH 网关公钥记录。非标准端口记录使用 `[主机]:端口`。保存到 `~/.jsa/known_hosts` 或在向导中指定文件。
2. 运行 `jsa init`，选择 API 自动发现、粘贴 SSH 命令、手动登记或导入新版 YAML。SSH 命令只接受 `ssh [-p 端口] 路由用户@网关`，不会执行原文。使用公钥时先将密钥加载到本机 ssh-agent。
3. API 方式使用 HTTPS。选择 Access Key、账号密码换短期 Token 或已有 Token。需要再次认证时在本人终端运行 `jsa auth login`，再运行 `jsa assets sync`。API 身份与 SSH 连接身份独立。
4. 从下列示例中把 `production-01` 换成列表中的唯一 ID。先核对账号与地址。

```sh
jsa doctor
jsa assets list
jsa inspect disk production-01
jsa inspect all production-01 --service nginx.service --json
jsa inspect cpu production-01 production-02 --json
```

`inspect all` 默认检查系统、CPU、内存、磁盘和网络，传入 `--service` 后追加指定服务。服务状态依赖 systemd。目标需支持 SSH exec、POSIX shell、hostname -I、id 和 Linux 常用系统工具。仅支持固定账号与 IP，不支持登录后人工选择资产的菜单。

## 等待验证与管理权限

CLI 交互时在终端验证，MCP 调用时可在本机浏览器接手。无浏览器时在同一账号下运行 `jsa auth verify TASK_ID`。审批中可关闭终端，使用 `jsa tasks list` 和 `jsa tasks status TASK_ID --json` 查询。不要重复提交。审批缺少可信查询地址时到 JumpServer 核实。取消无法撤销已执行操作。

默认 `readonly` 仅允许预设查询。仅本人在交互终端运行 `jsa policy set production-01 confirm` 才能启用逐次确认的自定义操作。`jsa policy reset production-01` 恢复只读。`full` 允许授权范围内免常规确认，风险较高。任何模式都受服务端权限限制。

## 接入 Agent

先在终端完成初始化。以下命令默认预览，确认路径后再添加 `--apply`。支持 `codex`、`claude`、`cursor` 和 `openclaw` 的配置适配，需在目标客户端验证。

```sh
jsa skills list
jsa skills install --client codex
jsa skills install --client codex --apply
jsa mcp install --client codex
jsa mcp install --client codex --apply
jsa mcp status --client codex
```

也可将客户端 stdio 命令设为 `jsa`，参数为 `["mcp","serve"]`。客户端要能从 PATH 找到该程序。卸载使用 `skills uninstall` 或 `mcp uninstall`，先预览再应用。通过 `jsa schema --json` 查看命令。退出码 7 表示等待人工操作，按 `meta.task_id` 跟踪任务。

## 开发与限制

在仓库根目录运行 `go build -o build/jsa.exe ./cmd/jsa`，其他平台可去掉 .exe。检查使用 `go vet ./...`、`go test ./...` 和 `go test -race ./internal/...`。分发测试还需要 Node.js、npm、tar 和系统脚本解释器。

Go 版不读取或迁移旧 Python 版配置。历史源码不参与 Go 构建，勿加载旧的 jumpserver-agent Skill。参阅[真实部署验证清单](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/validation/jumpserver-v3.md)与[平台记录](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/validation/platforms.md)。
