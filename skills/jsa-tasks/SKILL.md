---
name: jsa-tasks
description: 查询或取消 JumpServer 等待中的任务
---

先遵循 [jsa-shared](../jsa-shared/SKILL.md)。Agent 调用 CLI 时追加 `--json --non-interactive`，禁止索取凭据。

运行 jsa tasks list 查找编号，使用 jsa tasks status <id> 查询原任务。等待审批或验证期间不要重新提交。仅在用户要求时运行 jsa tasks cancel <id>，提醒取消不能撤销已发生的操作。
