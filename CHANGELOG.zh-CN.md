# 更新日志

[English](CHANGELOG.md)

本文件记录本项目的所有重要变更。

格式基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [1.2.0] - 2026-12-25

- 新增 `jsa ssh trust`。初始化可在核实指纹后保存 SSH 主机公钥和 HTTPS 证书指纹，`doctor` 可检查网关记录。
- 单账号资产支持直接使用 UUID。修复连接账号别名、连续巡检限流、参数校验、帮助和超时处理。
- 二进制未签名及公证。请使用 `checksums.txt` 校验独立下载的归档。

## [1.1.0] - 2026-12-25

- 新增 `jsa update`，支持独立程序及 npm、pnpm 全局安装升级。使用 `--check --json` 只读检查版本。
- 独立同步 Codex、Claude、Cursor 和 OpenClaw 的受管技能，支持 `--skills-layout separate|suite` 切换布局。默认保护本地修改，强制覆盖前自动备份。
- 旧版用户请先通过原安装渠道升级。本版二进制未签名及公证，请用 `checksums.txt` 校验独立下载的归档。

## [1.0.3] - 2026-12-24

- npm 按平台安装原生程序，移除安装时对 GitHub 的依赖。

## [1.0.1] - 2026-12-24

- npm 发布包直接收录仓库 README、MIT 许可证及完整包信息。

## [1.0.0] - 2026-12-24

- 新增 Go 版 jsa、六平台安装包和 npm 安装入口。
- 新增 Go CLI、默认只读巡检、用户级后台进程、六个内嵌 Skills 和 MCP stdio 服务。
- 命令体系与数据格式已更换。重新初始化 ~/.jsa 目录，不兼容 Python 版命令或清单。

## [0.1.0] - 2026-12-22

首次公开发布。

### 新增

- 在 Windows 本机登记 JumpServer 机器，并通过 CLI `jsa`、[Skill](skills/jumpserver-agent/SKILL.md) 或 MCP stdio 服务 `jsa-mcp` 调用。
- 支持 `ssh_key`、`route`、`token` 三种认证。密码保存在 Windows 凭据管理器，SSH 密钥通过 Windows ssh-agent 签名。MFA 与凭据更新使用本机弹窗。
- 按机器设置 `readonly`、`confirm`（默认）或 `full` 权限。固定查询为 `hostname` 和 `disk_usage`。其他命令、脚本与 `--sudo` 按所选权限模式处理。
- 支持多台机器并发连接，并按 `task_id` 复用会话。同一任务同一机器上的命令串行执行，每条命令在独立 Bash 进程中运行。
- 持久化请求标识，可用 `status` 查询完成记录。遇到 `outcome_unknown` 时，须先核实远程实际结果，再考虑重试。
- 执行前核验远程 IP 和可选的 Linux 账号。通过 known_hosts 文件信任 JumpServer 网关。

### 安全

- 清单、凭据和可信主机记录保存在本机私有目录。不要把密码写入 inventory JSON。
- 任务 ID 只用于分隔工作状态，不能作为访问控制边界。CLI 与 MCP 仅向同一 Windows 用户下的可信本地 Agent 开放。
- 断线、超时或返回 `outcome_unknown` 后，不要盲目重试。
