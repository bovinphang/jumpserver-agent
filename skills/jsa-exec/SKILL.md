---
name: jsa-exec
description: 经授权在 JumpServer 资产执行命令或脚本
---

先遵循 [jsa-shared](../jsa-shared/SKILL.md)。Agent 调用 CLI 时追加 `--json --non-interactive`，禁止索取凭据。

优先用 jsa inspect。确需执行时，展示目标、账号、完整操作和影响，请用户确认。使用 jsa exec <asset> --command <command> 或 --script-text <script>，参数作为单独字符串传入。不得尝试绕过策略，遇到等待按任务编号跟踪。
