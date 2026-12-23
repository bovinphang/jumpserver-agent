---
name: jsa-auth
description: 检查 JumpServer 登录状态或等待本机验证
---

先遵循 [jsa-shared](../jsa-shared/SKILL.md)。Agent 调用 CLI 时追加 `--json --non-interactive`，禁止索取凭据。

运行 jsa auth status。需要登录时，请用户在本机独立终端执行 jsa auth login。等待验证时由用户通过浏览器或 jsa auth verify 操作，禁止要求用户在对话中提供验证码。
