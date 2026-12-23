---
name: jsa-inspect
description: 按预设项目只读巡检 Linux 资产
---

先遵循 [jsa-shared](../jsa-shared/SKILL.md)。Agent 调用 CLI 时追加 `--json --non-interactive`，禁止索取凭据。

先核对目标。运行 jsa inspect disk <asset> 检查磁盘，也可选 system、cpu、memory、network、service 或 all。只汇报实际返回的指标、异常及未完成的检查，不自动修复。
