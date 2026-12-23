---
name: jsa-assets
description: 按名称查找并核实 JumpServer 资产和会话
---

先遵循 [jsa-shared](../jsa-shared/SKILL.md)。Agent 调用 CLI 时追加 `--json --non-interactive`，禁止索取凭据。

通过 jsa assets list 或 jsa assets search <keyword> 查找，用 jsa assets get <asset> 核对地址和账号。多个匹配时请用户选择。用 jsa sessions list 查看连接，仅按用户要求使用 jsa sessions connect <asset> 或 jsa sessions disconnect <asset>。
