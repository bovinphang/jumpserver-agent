# JumpServer Agent

[English](README.md) · [更新日志](CHANGELOG.zh-CN.md) · [安全说明](SECURITY.md) · [MIT](LICENSE)

在 Windows 本机手动登记 JumpServer 机器，供可信的 AI Agent 通过 CLI、Skill 或 MCP stdio 调用。支持 SSH 公钥、路由账号密码和临时 Token，登录后需直接进入目标 Linux。需要人工选资产的菜单不在支持范围。

## 安装

需要 Python 3.10+（含 tkinter）、系统 OpenSSH 客户端和 .NET Framework 4.x 的 64 位 C# 编译器。目标机需要 POSIX 登录 shell、Bash、hostname -I、id、base64。开发环境在项目目录运行以下 PowerShell 命令。

```powershell
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install ".[mcp]"
.\.venv\Scripts\Activate.ps1
jsa --help
```

只用 CLI 可将安装目标换成点号。安装后可用 `jsa` 或 `python -m jumpserver_agent.cli` 调用。更新版本前先结束任务并等待旧服务退出。

## 首次登记

使用 SSH 公钥时，先由本人将公钥登记到 JumpServer 的「登录 SSH 公钥」，再用 Windows ssh-agent 加载对应加密私钥。使用 `ssh-add -T "$HOME\.ssh\jumpserver_agent.pub"` 核对代理是否能签名。私钥和解锁口令只留在本机。

建议另建别名，例如 `jsa add demo-key`。选择 `ssh_key`，用户名填写页面第二条命令中最后一个 @ 之前的完整路由用户名（用户#资产账号#资产 UUID），输入对应 .pub 文件路径，默认 ~/.ssh/jumpserver_agent.pub。此模式不保存密码，不自动回退 Token。网关如要求 MFA，在本机弹窗输入。用 `jsa exec demo-key --query hostname` 验证，后续沿用返回的 task_id，断开后新建连接可能需要再次验证。

1. 向运维取得已验证的堡垒机公钥记录，非标准端口使用 [主机]:端口 格式。放在用户目录下的 .jumpserver-agent/known_hosts 或在登记时提供绝对路径。密钥变更先通过可信渠道核验，不自动信任扫描结果。
2. 运行 `jsa add demo-a`。主机和端口填 JumpServer 网关，目标 IP 填资产实际 IP，建议填写预期 Linux 用户名。验证会使用 hostname -I 和 id。目标不匹配不会执行任务。
3. route 填写 JumpServer 提供的完整路由用户名，token 填临时用户名。不要粘贴整条 SSH 命令。密码在本机弹窗输入，OTP 仅传给 OpenSSH。认证失败可在弹窗更新凭据，过期 Token 同时更新用户名。手动轮换使用 `jsa edit demo-a`，需要重录密码。
4. 再次 add 其他别名。配置位于 `%USERPROFILE%\.jumpserver-agent\inventory.json`，可通过 JSA_HOME 指定私有目录。参见 [虚构示例](config.example.json)。相对 known_hosts 路径从配置目录解析。勿复制其他机器的 id、credential_version 或向 JSON 写入密码。修改网关、账号或认证方式务必使用 edit 重新绑定凭据。

## 调用

```powershell
jsa list
$task = (jsa connect demo-a | ConvertFrom-Json).task_id
if (-not $task) { throw '未取得任务标识' }
jsa exec demo-a --query hostname --task $task
jsa exec demo-b --query disk_usage --task $task
jsa status demo-a --task $task
jsa disconnect demo-a --task $task
jsa disconnect demo-b --task $task
```

也可直接 `jsa exec demo-a "hostname" --task $task` 或 `jsa exec demo-a --script .\check.sh --task $task`。脚本按 UTF-8 读取。--sudo 使用 sudo -n，不代输提权密码。固定查询仅有 hostname 和 disk_usage（df -h）。readonly 只允许固定查询，默认 confirm 对原始命令、脚本和提权逐条弹窗，full 在已授权范围内免额外确认。生产变更先备份、预览并准备回退。不要在命令或输出中传递秘密。

首次请求返回 task_id，同一任务用同一标识。不同任务或机器独立连接，同一任务同机串行。每条命令在独立 Bash 中执行，不依赖上次 cd 或 export。环境变量 JSA_SESSION_IDLE 和 JSA_SERVICE_IDLE 分别指定连接和服务空闲秒数，默认 600 和 60，服务启动时读取。命名管道与凭据按 Windows 用户隔离，同一用户下的 Agent 必须可信。任务 ID 不能作为安全边界。

检查 JSON 的 status、exit_code、truncated。completed 仍需检查远程退出码。CLI 结果未知返回 124，其他本地失败返回 125。执行等待预算 --timeout 默认为 300 秒，含排队与认证，范围 1 至 86400。请求 JSON 上限 256 KiB，远程输出截取前 8 MiB。断线或超时后禁止盲目重试。使用 `jsa status demo-a --task $task --request 请求ID` 查询 request_state。outcome_unknown 需核实远程实际结果，unknown 表示未找到匹配记录。请求标识和完成状态保存在私有目录 requests.sqlite3。丢失历史后无法依赖去重。

## Agent 接入

将 [Skill](skills/jumpserver-agent/SKILL.md) 所在文件夹放入 Agent 的技能目录，并让 jsa 在 PATH 中可用。MCP 客户端选择 stdio，command 使用安装目录下 Scripts/jsa-mcp.exe 的绝对路径，args 为空。也可使用安装环境 python.exe 和参数 ["-m","jumpserver_agent.mcp_server"]。两种入口使用相同 Windows 用户和 JSA_HOME。工具提供 list_machines、connect、execute、status、disconnect。execute 接收 machine、task_id 和 query、command、script 文本三选一。不同入口沿用 task_id 即可复用连接。

## 验证与回退

Python 包和 C# 弹窗源码位于 `src/jumpserver_agent/`。在仓库根目录激活虚拟环境后，先以可编辑模式安装，让命令行和后台进程加载工作区源码。

```powershell
python -m pip install -e ".[mcp]" ruff mypy
python -X utf8 -m unittest discover -s tests -v
python -m compileall -q src/jumpserver_agent
ruff check src tests
mypy --ignore-missing-imports src/jumpserver_agent
python -m pip wheel --no-deps . -w dist
```

测试不连接外部机器。Windows 集成用例临时写入随机测试凭据，检验 AskPass 读取后删除，服务测试使用独立目录。回退前停止提交请求，核实未知结果并断开任务，恢复旧版本和原配置。不要将本机清单、凭据、可信记录或会话数据提交到仓库。
