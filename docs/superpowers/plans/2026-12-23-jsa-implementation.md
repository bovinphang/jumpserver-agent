# JumpServer Agent CLI 1.0 详细实施计划

> **执行者须知**　按任务勾选。用户选择委派时使用 `superpowers:subagent-driven-development`，选择当前会话执行时使用 `superpowers:executing-plans`。本计划不授权发布、推送、访问生产资产或修改用户凭据。

**目标**　让普通用户和 Agent 通过同一个跨平台 `jsa` 安全完成资产登记、认证、只读巡检和经授权的远程操作。

**架构**　Cobra 和 MCP 共用应用服务，后台进程管理 SSH 与任务，Skills 描述调用规则。操作策略在共享执行入口强制实施。旧 Python 接口不延续。

**技术栈**　Go、Cobra、Huh、Go SSH、官方 Go MCP SDK、YAML、SQLite、系统密钥环、GitHub Actions、GoReleaser、Node.js、PowerShell 和 Shell。

---

## 执行前阅读

- 依据 [已评审设计](../specs/2026-12-23-jsa-design.md)，基线为 `83cd9d5`。这里列出未来操作及预期结果，所有复选框均未执行。阶段 0 至 7 共享一条交付路径，各阶段可独立验收。
- 执行时在基线之上的独立工作树使用 `feature/jsa-go`。先核对 `git status --short --branch` 和 `git log -1 --oneline`，保留无关变更。当前规划机为 Windows amd64，检测到 Go 1.26.7、Node 24.15.0、npm 11.12.1，PATH 未发现 GoReleaser。这些是环境记录，不是最低版本。
- 先读旧版 `src/jumpserver_agent/` 下的 policy.py、ssh.py、sessions.py、daemon.py、ipc.py 和 mcp_server.py，对照 `tests/test_policy.py`、`tests/test_ssh.py`、`tests/test_acceptance.py` 识别必须保留的安全行为。参考本地 `D:/code/github/cli` 的 cmd、errs、skills/lark-shared、scripts/install.js 和发布工作流，不引入旧命令别名。
- 计划按用户要求限于设计和测试契约，不预写生产实现。没有真实实例时先做可逆的离线验证，依赖真实响应的分支按未验证处理。常规 CI 只访问本地模拟服务和临时用户目录，不将任何真实响应、地址、令牌或用户配置加入 Git。

## 文件职责与依赖索引

| 编号 | 前置 | 交付 | 主文件 |
| --- | --- | --- | --- |
| 01 | 无 | 工具链与模块 | `go.mod` |
| 02 | 01 | v3 接口证据 | `docs/validation/jumpserver-v3.md` |
| 03 | 01 | 平台依赖试验 | `tests/integration/platform_test.go` |
| 04 | 01 | 命令入口与结果 | `cmd/jsa/main.go` |
| 05 | 04 | 用户目录与初始化 | `internal/config/config.go` |
| 06 | 05 | 手动资产与信任 | `internal/assets/local.go` |
| 07 | 06、03 | 首次磁盘巡检 | `internal/app/inspect.go` |
| 08 | 04、03 | 凭据边界 | `internal/credential/store.go` |
| 09 | 08、02 | 三种 API 登录 | `internal/auth/login.go` |
| 10 | 09、06 | 资产来源与同步 | `internal/assets/import.go` |
| 11 | 09、10、07 | 连接认证与令牌 | `internal/ssh/auth.go` |
| 12 | 10、04 | 策略与确认 | `internal/policy/decision.go` |
| 13 | 07 | 六类只读查询 | `internal/inspect/catalog.go` |
| 14 | 11、12、13 | 共享执行入口 | `internal/app/execute.go` |
| 15 | 03、04 | 后台进程与本地通信 | `internal/daemon/server.go` |
| 16 | 15、14 | 会话池与并发 | `internal/sessions/pool.go` |
| 17 | 15、16 | 任务存储与恢复 | `internal/storage/sqlite.go` |
| 18 | 11、17 | MFA 与审批 | `internal/auth/browser.go` |
| 19 | 14、18 | 命令描述与技能 | `internal/schema/catalog.go` |
| 20 | 19、18 | MCP 协议与客户端 | `internal/mcp/server.go` |
| 21 | 20 | 构建矩阵与质量检查 | `.goreleaser.yaml` |
| 22 | 21 | npm 与脚本安装 | `packaging/npm/package.json` |
| 23 | 21、22 | 发布顺序与重试 | `.github/workflows/release.yml` |
| 24 | 23 | 文档与发布验收 | `README.md` |

## 执行和验证约定

1. 每项先建立表驱动测试，正常、拒绝和异常分别断言。测试文件使用外部测试包 `integration_test`。测试边界为进程、临时文件、测试服务或可观察状态。调用 CLI 时从当前模块构建临时二进制，绝不调用 PATH 中同名旧程序。测试固定时钟和随机临时目录，清空外部代理与真实凭据引用。
2. 首项先从公开仓库地址核实模块名，运行 `go mod init github.com/bovinphang/jumpserver-agent-cli` 建立模块声明以便运行测试。先让测试针对明确缺失的能力失败。依赖下载失败、编译环境损坏和未匹配测试不算有效红灯。后续每次只解决一个失败断言。
3. 提交前检查变更过的 Go 文件格式，并运行下列命令。第一阶段尚无可执行包时仅运行已有包。Go 编译与测试承担类型检查。固定依赖时清点 go.mod 和 go.sum 的差异，仅随实际使用该依赖的任务暂存。不要使用全量暂存。

```sh
gofmt -l .
go vet ./...
go test ./... -count=1
go build ./...
git diff --check
```

预期格式检查无输出，其他命令退出 0。对并发任务在支持竞态检测的运行器增加 `go test -race ./... -count=1`。文档、脚本及发布任务还需核对各自的原生工具结果。提交前用 `git diff --cached --check` 和 `git diff --cached --stat` 检查范围。

## 共用验收样本

使用虚构资产 `production-01`，关联测试服务凭据，模拟根分区使用率 62%。所有测试在隔离环境执行。下列是预期字段子集，运行时任务编号不作固定值匹配。

| 情形 | 退出码 | JSON 断言 | 额外断言 |
| --- | ---: | --- | --- |
| 已授权只读巡检 | 0 | `{"ok":true,"status":"ok","data":{"usage_percent":62}}` | 一次远程查询 |
| 只读身份提交脚本 | 4 | `{"ok":false,"status":"error","code":"POLICY_DENIED"}` | 零次远程执行 |
| 本机需要 MFA | 7 | `{"status":"pending","code":"MFA_REQUIRED","meta":{"retryable":false}}` | 存在非空 meta.task_id，无验证码 |
| 等待审批 | 7 | `{"status":"pending","code":"APPROVAL_PENDING"}` | 查询同一编号，不重新申请 |
| 等待到期 | 8 | `{"status":"error","code":"TASK_TIMEOUT"}` | 迟到的审批不能重新调度 |

公共任务流程为 pending_mfa 或 pending_approval → 复核权限和身份 → 只读进入 running，变更进入 pending_confirmation → completed、failed、expired 或 cancelled。任务状态与结果封装的 status 分开，任务状态放在 data.state。对已发出但结果未知的执行记录 failed 和禁止重试原因，不宣称远程已撤销。

## Phase 0　技术验证

### 01　工具链与模块

**前置**　无。**测试入口**　`TestToolchain`。

- 新增 `go.mod`
- 首次解析外部依赖时生成 `go.sum`
- 新增 `docs/validation/platforms.md`
- 新增 `tests/integration/toolchain_test.go`（验收测试）

- [ ] 先写断言。本机工具链有一行真实运行记录，其余组合逐项标明验证状态。
- [ ] 运行 `go test ./tests/integration -run '^TestToolchain$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 先在隔离目录探测 Go、Node、SQLite、密钥环及 SSH 依赖。
- [ ] 按仓库公开地址确定模块路径，记录已验证版本与 CGO 要求，核对模块声明并固定实际引入的依赖。
- [ ] 测试核对运行平台、Go 环境与模块路径，构建不得依赖开发机私有目录。
- [ ] 重跑 `go test ./tests/integration -run '^TestToolchain$' -count=1 -v`，确认输出包含 `--- PASS: TestToolchain`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- go.mod docs/validation/platforms.md tests/integration/toolchain_test.go
git diff --cached --check
git commit -m "test: 工具链与模块"
```

### 02　v3 接口证据

**前置**　01。**测试入口**　`TestCapabilities`。

- 新增 `docs/validation/jumpserver-v3.md`
- 新增 `tests/fixtures/v3/capabilities.json`
- 新增 `tests/integration/capabilities_test.go`（验收测试）

- [ ] 先写断言。授权账号两页共三条资产，另一个账号零条，审批分别返回等待、允许、拒绝和过期。
- [ ] 运行 `go test ./tests/integration -run '^TestCapabilities$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 在获授权的测试实例核对 /api/docs/。
- [ ] 按实例版本记录登录、分页、资产账号、连接令牌、审批查询的请求方法、路径、字段、权限和错误。
- [ ] 仅保留脱敏结构，区分已验证、不支持和未验证。
- [ ] 缺少实例时继续本地模拟测试，禁止把模拟结果当作实测。
- [ ] 重跑 `go test ./tests/integration -run '^TestCapabilities$' -count=1 -v`，确认输出包含 `--- PASS: TestCapabilities`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- docs/validation/jumpserver-v3.md tests/fixtures/v3/capabilities.json tests/integration/capabilities_test.go
git diff --cached --check
git commit -m "test: v3 接口证据"
```

### 03　平台依赖试验

**前置**　01。**测试入口**　`TestPlatform`。

- 新增 `tests/integration/platform_test.go`（验收测试）
- 修改 `docs/validation/platforms.md`

- [ ] 先写断言。临时 SQLite 写入后重开可读，随机测试凭据可读回并清除，无密钥环时进程结束即失效。
- [ ] 运行 `go test ./tests/integration -run '^TestPlatform$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 在原生运行器用临时目录及隔离用户验证事务、系统凭据、ssh-agent 签名、本地 IPC 和回环浏览器回调。
- [ ] 缺失能力逐项记录并测试降级。
- [ ] 确认二进制可在没有 Go 的环境启动后再固定构建矩阵。
- [ ] 重跑 `go test ./tests/integration -run '^TestPlatform$' -count=1 -v`，确认输出包含 `--- PASS: TestPlatform`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- tests/integration/platform_test.go docs/validation/platforms.md
git diff --cached --check
git commit -m "test: 平台依赖试验"
```

## Phase 1　工程基础与首次巡检

### 04　命令入口与结果

**前置**　01。**测试入口**　`TestEnvelope`。

- 新增 `cmd/jsa/main.go`
- 新增 `internal/cli/root.go`
- 新增 `internal/output/result.go`
- 新增 `internal/output/exit.go`
- 新增 `tests/integration/envelope_test.go`（验收测试）

- [ ] 先写断言。version --json 返回 0 和单个 JSON，未知参数返回 2，诊断仅见于 stderr。
- [ ] 运行 `go test ./tests/integration -run '^TestEnvelope$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 入口只接收进程参数并返回退出码。
- [ ] Cobra 关闭默认重复报错，统一注册全局参数。
- [ ] 按设计第 3 节逐一映射 0 至 9，定义成功、等待、失败三类结果。
- [ ] 测试中分离 stdout 和 stderr，覆盖 quiet 与 json 并用。
- [ ] 重跑 `go test ./tests/integration -run '^TestEnvelope$' -count=1 -v`，确认输出包含 `--- PASS: TestEnvelope`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- cmd/jsa/main.go internal/cli/root.go internal/output/result.go internal/output/exit.go tests/integration/envelope_test.go
git diff --cached --check
git commit -m "feat: 命令入口与结果"
```

### 05　用户目录与初始化

**前置**　04。**测试入口**　`TestInit`。

- 新增 `internal/config/config.go`
- 新增 `internal/config/files.go`
- 新增 `internal/cli/init.go`
- 新增 `internal/cli/doctor.go`
- 新增 `tests/integration/init_test.go`（验收测试）

- [ ] 先写断言。空 HOME 完成手动向导，第二次初始化不覆盖，非法 YAML 报 2，非交互缺参立即返回。
- [ ] 运行 `go test ./tests/integration -run '^TestInit$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 绑定 --config，按设计第 4 节写入版本 1 默认值。
- [ ] Huh 只在可信终端启用。
- [ ] 校验 URL、端口、正超时与并发上限，临时文件写完后原子替换。
- [ ] doctor 检查路径权限、可信公钥和认证能力，隐藏敏感值。
- [ ] 重跑 `go test ./tests/integration -run '^TestInit$' -count=1 -v`，确认输出包含 `--- PASS: TestInit`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/config/config.go internal/config/files.go internal/cli/init.go internal/cli/doctor.go tests/integration/init_test.go
git diff --cached --check
git commit -m "feat: 用户目录与初始化"
```

### 06　手动资产与信任

**前置**　05。**测试入口**　`TestIdentity`。

- 新增 `internal/assets/local.go`
- 新增 `internal/ssh/identity.go`
- 新增 `internal/cli/assets.go`
- 新增 `tests/integration/identity_test.go`（验收测试）

- [ ] 先写断言。同名不同 ID 时拒绝猜测，未知网关、公钥变化、目标 IP 或账号不符时巡检调用次数均为零。
- [ ] 运行 `go test ./tests/integration -run '^TestIdentity$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 资产按实例和唯一 ID 区分，记录实际地址和账号。
- [ ] 使用已核验的 known_hosts 校验网关，连接后验证目标地址和账户。
- [ ] 验证失败立即关闭连接，禁止自动写入信任记录。
- [ ] 重跑 `go test ./tests/integration -run '^TestIdentity$' -count=1 -v`，确认输出包含 `--- PASS: TestIdentity`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/assets/local.go internal/ssh/identity.go internal/cli/assets.go tests/integration/identity_test.go
git diff --cached --check
git commit -m "feat: 手动资产与信任"
```

### 07　首次磁盘巡检

**前置**　06、03。**测试入口**　`TestFirstDisk`。

- 新增 `internal/app/inspect.go`
- 新增 `internal/inspect/disk.go`
- 新增 `internal/ssh/client.go`
- 新增 `internal/cli/inspect.go`
- 新增 `tests/fixtures/disk.txt`
- 新增 `tests/integration/firstdisk_test.go`（验收测试）

- [ ] 先写断言。假 SSH 服务返回根分区 62%，CLI 与 JSON 均显示 62，断连不能被显示成 0%。
- [ ] 运行 `go test ./tests/integration -run '^TestFirstDisk$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 以可替换的只读会话接口连接系统 ssh-agent。
- [ ] 只调度固定磁盘查询，解析挂载点与百分比，异常行显式报错。
- [ ] 接通 init、assets list、inspect disk，先以单请求会话验收。
- [ ] 重跑 `go test ./tests/integration -run '^TestFirstDisk$' -count=1 -v`，确认输出包含 `--- PASS: TestFirstDisk`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/app/inspect.go internal/inspect/disk.go internal/ssh/client.go internal/cli/inspect.go tests/fixtures/disk.txt tests/integration/firstdisk_test.go
git diff --cached --check
git commit -m "feat: 首次磁盘巡检"
```

## Phase 2　认证与资产

### 08　凭据边界

**前置**　04、03。**测试入口**　`TestCredential`。

- 新增 `internal/credential/store.go`
- 新增 `internal/credential/memory.go`
- 新增 `internal/output/redact.go`
- 新增 `tests/integration/credential_test.go`（验收测试）

- [ ] 先写断言。同名用户在两个服务上互不可见，禁用密钥环后仅本进程可读，导出、日志和错误中无测试标记。
- [ ] 运行 `go test ./tests/integration -run '^TestCredential$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 凭据索引包含服务地址、用户和用途。
- [ ] 密钥环失败时明确提示仅存内存。
- [ ] 仅保留必要的密钥和有效期，禁止把密码、验证码或连接令牌写入配置与任务库。
- [ ] 退出登录清理对应凭据。
- [ ] 重跑 `go test ./tests/integration -run '^TestCredential$' -count=1 -v`，确认输出包含 `--- PASS: TestCredential`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/credential/store.go internal/credential/memory.go internal/output/redact.go tests/integration/credential_test.go
git diff --cached --check
git commit -m "feat: 凭据边界"
```

### 09　三种 API 登录

**前置**　08、02。**测试入口**　`TestLogin`。

- 新增 `internal/auth/login.go`
- 新增 `internal/jumpserver/client.go`
- 新增 `internal/cli/auth.go`
- 新增 `tests/integration/login_test.go`（验收测试）

- [ ] 先写断言。Access Key、密码换 Token、手动 Token 均能查询当前身份，过期返回 AUTH_EXPIRED，不切换账号。
- [ ] 运行 `go test ./tests/integration -run '^TestLogin$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 依照阶段 0 的已核验契约实现三条独立路径。
- [ ] 标准 HTTP 客户端校验证书，限制超时和跨域凭据转发。
- [ ] 登录、状态、注销共用凭据接口。
- [ ] 用本地 httptest 服务覆盖 401、403、限流与异常响应。
- [ ] 重跑 `go test ./tests/integration -run '^TestLogin$' -count=1 -v`，确认输出包含 `--- PASS: TestLogin`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/auth/login.go internal/jumpserver/client.go internal/cli/auth.go tests/integration/login_test.go
git diff --cached --check
git commit -m "feat: 三种 API 登录"
```

### 10　资产来源与同步

**前置**　09、06。**测试入口**　`TestInventory`。

- 新增 `internal/assets/import.go`
- 新增 `internal/assets/sync.go`
- 新增 `internal/jumpserver/assets.go`
- 修改 `internal/cli/assets.go`
- 新增 `tests/integration/inventory_test.go`（验收测试）

- [ ] 先写断言。粘贴、手动、导入、API 四种来源均为 readonly，第二页请求失败保留旧清单，导出无密钥。
- [ ] 运行 `go test ./tests/integration -run '^TestInventory$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 解析允许的 SSH 参数而不执行原文。
- [ ] 只接受新版 YAML，拒绝导入提权。
- [ ] 按实例和用户分页、去重、完整后替换。
- [ ] 注册 list、search、get、add、edit、remove、sync、import、export，移除仅影响本地。
- [ ] 权限撤销禁止使用旧缓存继续执行。
- [ ] 重跑 `go test ./tests/integration -run '^TestInventory$' -count=1 -v`，确认输出包含 `--- PASS: TestInventory`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/assets/import.go internal/assets/sync.go internal/jumpserver/assets.go internal/cli/assets.go tests/integration/inventory_test.go
git diff --cached --check
git commit -m "feat: 资产来源与同步"
```

### 11　连接认证与令牌

**前置**　09、10、07。**测试入口**　`TestConnection`。

- 新增 `internal/ssh/auth.go`
- 新增 `internal/jumpserver/tokens.go`
- 新增 `internal/auth/challenge.go`
- 新增 `tests/integration/connection_test.go`（验收测试）

- [ ] 先写断言。公钥、路由密码、手动和自动连接令牌分别成功，审批等待不产生连接，令牌过期不降级。
- [ ] 运行 `go test ./tests/integration -run '^TestConnection$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 按用户选择绑定资产账号和认证方式。
- [ ] 分开处理 API Token 与连接令牌。
- [ ] 按已验证的响应区分 MFA、审批、拒绝和过期。
- [ ] 只返回不含秘密的状态，待处理分支交给阶段 4。
- [ ] 重跑 `go test ./tests/integration -run '^TestConnection$' -count=1 -v`，确认输出包含 `--- PASS: TestConnection`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/ssh/auth.go internal/jumpserver/tokens.go internal/auth/challenge.go tests/integration/connection_test.go
git diff --cached --check
git commit -m "feat: 连接认证与令牌"
```

## Phase 3　执行与权限

### 12　策略与确认

**前置**　10、04。**测试入口**　`TestPolicy`。

- 新增 `internal/policy/decision.go`
- 新增 `internal/policy/store.go`
- 新增 `internal/cli/policy.go`
- 新增 `tests/integration/policy_test.go`（验收测试）

- [ ] 先写断言。三种策略分别覆盖预设查询、自定义命令、脚本、提权。MCP 和非交互请求不能提升权限。
- [ ] 运行 `go test ./tests/integration -run '^TestPolicy$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 实现 list、get、set、reset。
- [ ] 策略单独存储，未知模式拒绝。
- [ ] 确认绑定用户、资产、账号与操作摘要，变更内容使旧确认失效。
- [ ] 审批后恢复变更时即便 full 也要求重新确认。
- [ ] 重跑 `go test ./tests/integration -run '^TestPolicy$' -count=1 -v`，确认输出包含 `--- PASS: TestPolicy`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/policy/decision.go internal/policy/store.go internal/cli/policy.go tests/integration/policy_test.go
git diff --cached --check
git commit -m "feat: 策略与确认"
```

### 13　六类只读查询

**前置**　07。**测试入口**　`TestInspect`。

- 新增 `internal/inspect/catalog.go`
- 新增 `internal/inspect/system.go`
- 新增 `internal/inspect/cpu.go`
- 新增 `internal/inspect/memory.go`
- 新增 `internal/inspect/network.go`
- 新增 `internal/inspect/service.go`
- 修改 `internal/inspect/disk.go`
- 新增 `tests/integration/inspect_test.go`（验收测试）

- [ ] 先写断言。六类各含正常、工具缺失、空输出样本，非法服务名在连接前拒绝，all 返回部分失败。
- [ ] 运行 `go test ./tests/integration -run '^TestInspect$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 注册固定查询与独立解析器。
- [ ] 限定服务名类型和长度。
- [ ] 统一容量、百分比及网络计数单位，区分缺失和零值。
- [ ] 复用磁盘解析，综合巡检按类别保留成功值及失败原因。
- [ ] 重跑 `go test ./tests/integration -run '^TestInspect$' -count=1 -v`，确认输出包含 `--- PASS: TestInspect`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/inspect/catalog.go internal/inspect/system.go internal/inspect/cpu.go internal/inspect/memory.go internal/inspect/network.go internal/inspect/service.go internal/inspect/disk.go tests/integration/inspect_test.go
git diff --cached --check
git commit -m "feat: 六类只读查询"
```

### 14　共享执行入口

**前置**　11、12、13。**测试入口**　`TestExecution`。

- 新增 `internal/app/execute.go`
- 新增 `internal/cli/exec.go`
- 修改 `internal/app/inspect.go`
- 新增 `tests/integration/execution_test.go`（验收测试）

- [ ] 先写断言。readonly 下原始命令即使内容与预设查询相同也拒绝。确认取消不执行，远程失败报 9。
- [ ] 运行 `go test ./tests/integration -run '^TestExecution$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] CLI 与后续 MCP 使用同一授权入口。
- [ ] 请求只能选择一种操作，区分命令、脚本及提权语义。
- [ ] 先检查策略，再检查当前目标授权。
- [ ] 限制输出、传播取消，结果不明时禁止自动重试。
- [ ] 重跑 `go test ./tests/integration -run '^TestExecution$' -count=1 -v`，确认输出包含 `--- PASS: TestExecution`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/app/execute.go internal/cli/exec.go internal/app/inspect.go tests/integration/execution_test.go
git diff --cached --check
git commit -m "feat: 共享执行入口"
```

## Phase 4　后台、会话与任务

### 15　后台进程与本地通信

**前置**　03、04。**测试入口**　`TestDaemon`。

- 新增 `internal/daemon/server.go`
- 新增 `internal/ipc/pipe_windows.go`
- 新增 `internal/ipc/socket_unix.go`
- 新增 `internal/cli/daemon.go`
- 新增 `tests/integration/daemon_test.go`（验收测试）

- [ ] 先写断言。并发启动只产生一个实例，不同用户无权访问，活跃任务不触发空闲退出。
- [ ] 运行 `go test ./tests/integration -run '^TestDaemon$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] Windows 使用限当前用户命名管道，Unix 使用私有目录套接字并显式设置平台构建约束。
- [ ] 通过独占锁、就绪探测和版本握手协调启动。
- [ ] 实现 start、stop、restart、status，使用可控时钟验证退出条件。
- [ ] 重跑 `go test ./tests/integration -run '^TestDaemon$' -count=1 -v`，确认输出包含 `--- PASS: TestDaemon`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/daemon/server.go internal/ipc/pipe_windows.go internal/ipc/socket_unix.go internal/cli/daemon.go tests/integration/daemon_test.go
git diff --cached --check
git commit -m "feat: 后台进程与本地通信"
```

### 16　会话池与并发

**前置**　15、14。**测试入口**　`TestSessions`。

- 新增 `internal/sessions/pool.go`
- 新增 `internal/daemon/dispatch.go`
- 新增 `internal/cli/sessions.go`
- 新增 `tests/integration/sessions_test.go`（验收测试）

- [ ] 先写断言。同一身份与目标复用，不同实例、用户、资产、账号不能复用。并发设为 2 时第三个排队。
- [ ] 运行 `go test ./tests/integration -run '^TestSessions$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 将应用请求交给后台统一执行，按身份与目标分池并检查任务归属。
- [ ] 注销、凭据变化、撤权和空闲时关闭会话。
- [ ] 实现 list、connect、disconnect、status，批量查询按资产保存结果。
- [ ] 重跑 `go test ./tests/integration -run '^TestSessions$' -count=1 -v`，确认输出包含 `--- PASS: TestSessions`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/sessions/pool.go internal/daemon/dispatch.go internal/cli/sessions.go tests/integration/sessions_test.go
git diff --cached --check
git commit -m "feat: 会话池与并发"
```

### 17　任务存储与恢复

**前置**　15、16。**测试入口**　`TestRecovery`。

- 新增 `internal/storage/sqlite.go`
- 新增 `internal/tasks/state.go`
- 新增 `internal/tasks/recovery.go`
- 新增 `internal/cli/tasks.go`
- 新增 `tests/integration/recovery_test.go`（验收测试）

- [ ] 先写断言。两次审批通知最多启动一次只读请求，变更进入 pending_confirmation，重启不重放，超时返回 8。
- [ ] 运行 `go test ./tests/integration -run '^TestRecovery$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] SQLite 事务按当前状态和任务归属条件更新。
- [ ] 只有获得执行权的一方调度。
- [ ] 记录状态、操作摘要、到期时间和脱敏结果，不保存原始秘密。
- [ ] 实现 list、status、cancel、resume、logs。
- [ ] 取消与完成竞争时保留已知事实，未知结果要求核实。
- [ ] 重跑 `go test ./tests/integration -run '^TestRecovery$' -count=1 -v`，确认输出包含 `--- PASS: TestRecovery`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/storage/sqlite.go internal/tasks/state.go internal/tasks/recovery.go internal/cli/tasks.go tests/integration/recovery_test.go
git diff --cached --check
git commit -m "feat: 任务存储与恢复"
```

### 18　MFA 与审批

**前置**　11、17。**测试入口**　`TestApproval`。

- 新增 `internal/auth/browser.go`
- 新增 `internal/auth/terminal.go`
- 新增 `internal/tasks/approval.go`
- 修改 `internal/cli/auth.go`
- 新增 `tests/integration/approval_test.go`（验收测试）

- [ ] 先写断言。CLI 直接验证，Agent 请求退出码为 7，无浏览器可独立接手，重复回调和过期请求无效。
- [ ] 运行 `go test ./tests/integration -run '^TestApproval$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 仅绑定本机回环地址，校验请求来源、一次性上下文和有效期。
- [ ] auth verify 校验任务归属后接手。
- [ ] 按服务端能力查询审批，缺少可信结果则保持等待或超时。
- [ ] 通过后重新校验用户、策略与目标，拒绝则停止。
- [ ] 重跑 `go test ./tests/integration -run '^TestApproval$' -count=1 -v`，确认输出包含 `--- PASS: TestApproval`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/auth/browser.go internal/auth/terminal.go internal/tasks/approval.go internal/cli/auth.go tests/integration/approval_test.go
git diff --cached --check
git commit -m "feat: MFA 与审批"
```

## Phase 5　Agent 接入

### 19　命令描述与技能

**前置**　14、18。**测试入口**　`TestSkills`。

- 新增 `internal/schema/catalog.go`
- 新增 `internal/skills/install.go`
- 新增 `internal/cli/skills.go`
- 新增 `skills/embed.go`
- 新增 `skills/jsa-shared/SKILL.md`
- 新增 `skills/jsa-auth/SKILL.md`
- 新增 `skills/jsa-assets/SKILL.md`
- 新增 `skills/jsa-inspect/SKILL.md`
- 新增 `skills/jsa-exec/SKILL.md`
- 新增 `skills/jsa-tasks/SKILL.md`
- 新增 `tests/integration/skills_test.go`（验收测试）

- [ ] 先写断言。schema 与实际命令树一致，六个技能离线可装，重复安装不变，用户修改不被静默覆盖。
- [ ] 运行 `go test ./tests/integration -run '^TestSkills$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 由 Cobra 元数据生成 schema 和补全。
- [ ] 技能只引用已注册命令，等待时查询原任务。
- [ ] 提供 list、install、update、uninstall。
- [ ] 探测 Codex、Claude Code、Cursor、OpenClaw 的可用路径，先预览差异并保存管理清单。
- [ ] 重跑 `go test ./tests/integration -run '^TestSkills$' -count=1 -v`，确认输出包含 `--- PASS: TestSkills`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/schema/catalog.go internal/skills/install.go internal/cli/skills.go skills/embed.go skills/jsa-shared/SKILL.md skills/jsa-auth/SKILL.md skills/jsa-assets/SKILL.md skills/jsa-inspect/SKILL.md skills/jsa-exec/SKILL.md skills/jsa-tasks/SKILL.md tests/integration/skills_test.go
git diff --cached --check
git commit -m "feat: 命令描述与技能"
```

### 20　MCP 协议与客户端

**前置**　19、18。**测试入口**　`TestMCP`。

- 新增 `internal/mcp/server.go`
- 新增 `internal/mcp/tools.go`
- 新增 `internal/mcp/install.go`
- 新增 `internal/cli/mcp.go`
- 新增 `tests/integration/mcp_test.go`（验收测试）

- [ ] 先写断言。工具集合严格等于设计第 6 节的 12 项，stdio 无日志污染，相同输入在 CLI 和 MCP 产生相同业务码。
- [ ] 运行 `go test ./tests/integration -run '^TestMCP$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 官方 Go SDK 注册显式工具白名单。
- [ ] 适配结构化结果与 pending 状态，不透传敏感参数。
- [ ] 实现 serve、install、uninstall、status。
- [ ] 按客户端校验配置结构并原子合并，卸载仅移除本工具创建且未经外部修改的条目。
- [ ] 重跑 `go test ./tests/integration -run '^TestMCP$' -count=1 -v`，确认输出包含 `--- PASS: TestMCP`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- internal/mcp/server.go internal/mcp/tools.go internal/mcp/install.go internal/cli/mcp.go tests/integration/mcp_test.go
git diff --cached --check
git commit -m "feat: MCP 协议与客户端"
```

## Phase 6　构建、安装与发布演练

### 21　构建矩阵与质量检查

**前置**　20。**测试入口**　`TestMatrix`。

- 新增 `.goreleaser.yaml`
- 新增 `.github/workflows/ci.yml`
- 新增 `.github/workflows/integration.yml`
- 新增 `.github/workflows/security.yml`
- 新增 `tests/integration/matrix_test.go`（验收测试）

- [ ] 先写断言。三个系统各两种架构，六份归档与校验清单一一匹配，解压后 version 与标签一致。
- [ ] 运行 `go test ./tests/integration -run '^TestMatrix$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 按 Phase 0 结果选择原生构建或交叉编译，固定工具链，注入版本。
- [ ] CI 运行格式、静态检查、单元和集成测试。
- [ ] 用 goreleaser check 及 goreleaser release --snapshot 在全新临时工作树验收，不发布。
- [ ] 重跑 `go test ./tests/integration -run '^TestMatrix$' -count=1 -v`，确认输出包含 `--- PASS: TestMatrix`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- .goreleaser.yaml .github/workflows/ci.yml .github/workflows/integration.yml .github/workflows/security.yml tests/integration/matrix_test.go
git diff --cached --check
git commit -m "build: 构建矩阵与质量检查"
```

### 22　npm 与脚本安装

**前置**　21。**测试入口**　`TestInstall`。

- 新增 `packaging/npm/package.json`
- 新增 `packaging/npm/install.js`
- 新增 `packaging/npm/run.js`
- 新增 `packaging/npm/install.test.js`
- 新增 `scripts/install.sh`
- 新增 `scripts/install.ps1`
- 新增 `tests/integration/install_test.go`（验收测试）

- [ ] 先写断言。新用户路径含空格时仍可安装，下载损坏、版本不符、平台不支持均保留旧程序，离线包可直接启动。
- [ ] 运行 `go test ./tests/integration -run '^TestInstall$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 三渠道共用版本和文件名。
- [ ] npm 内置对应校验清单，脚本支持指定版本与稳定版。
- [ ] 先在临时目录验证再替换，检查 PATH 和 doctor，升级保留配置，降级检查格式。
- [ ] 用 node --test packaging/npm/install.test.js 和 npm pack --dry-run ./packaging/npm 核对包内容。
- [ ] 重跑 `go test ./tests/integration -run '^TestInstall$' -count=1 -v`，确认输出包含 `--- PASS: TestInstall`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- packaging/npm/package.json packaging/npm/install.js packaging/npm/run.js packaging/npm/install.test.js scripts/install.sh scripts/install.ps1 tests/integration/install_test.go
git diff --cached --check
git commit -m "build: npm 与脚本安装"
```

### 23　发布顺序与重试

**前置**　21、22。**测试入口**　`TestRelease`。

- 新增 `.github/workflows/release.yml`
- 新增 `docs/release.md`
- 新增 `tests/integration/release_test.go`（验收测试）

- [ ] 先写断言。标签移动、签名条件不足、附件不符均阻止正式发布，npm 失败后重试不重建已发布包。
- [ ] 运行 `go test ./tests/integration -run '^TestRelease$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 区分 beta、rc 与稳定标签。
- [ ] 固定提交、构建、签名与公证、生成最终清单、草稿校验、安装测试。
- [ ] 先核实 GitHub 产物再发布 npm，预发布使用 next，稳定版使用 latest。
- [ ] 规划及测试仅演练，公开发布需要独立授权。
- [ ] 重跑 `go test ./tests/integration -run '^TestRelease$' -count=1 -v`，确认输出包含 `--- PASS: TestRelease`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- .github/workflows/release.yml docs/release.md tests/integration/release_test.go
git diff --cached --check
git commit -m "build: 发布顺序与重试"
```

## Phase 7　文档与正式验收

### 24　文档与发布验收

**前置**　23。**测试入口**　`TestAcceptance`。

- 修改 `README.md`
- 修改 `README.zh-CN.md`
- 修改 `SECURITY.md`
- 修改 `CHANGELOG.md`
- 修改 `CHANGELOG.zh-CN.md`
- 新增 `docs/validation/release.md`
- 新增 `tests/integration/acceptance_test.go`（验收测试）

- [ ] 先写断言。全新用户按两种语言的快速入门完成首次巡检，拒绝授权时无远程操作。记录六平台运行证据与四客户端支持情况。
- [ ] 运行 `go test ./tests/integration -run '^TestAcceptance$' -count=1 -v`。确认上述场景至少一项因功能缺失失败，并记录具体断言。
- [ ] 核对所有命令示例与 schema，说明不兼容、凭据边界、恢复方式和卸载。
- [ ] Go 发布清单排除 Python 包与旧技能。
- [ ] 对照 v0.1.0 清点旧文件，单独评审退役范围，不清除用户数据。
- [ ] 未实测的组合显式标注，不能据此宣称通过。
- [ ] 重跑 `go test ./tests/integration -run '^TestAcceptance$' -count=1 -v`，确认输出包含 `--- PASS: TestAcceptance`。执行公共检查并记录结果。
- [ ] 仅暂存上述文件中实际产生的改动，按下列提交说明创建独立提交。

```sh
git add -- README.md README.zh-CN.md SECURITY.md CHANGELOG.md CHANGELOG.zh-CN.md docs/validation/release.md tests/integration/acceptance_test.go
git diff --cached --check
git commit -m "docs: 文档与发布验收"
```

## 阶段验收与停止条件

| 阶段 | 额外验收 | 不可继续的情况 |
| --- | --- | --- |
| 0 | 区分模拟、原生运行和实例验证，记录实例版本与响应字段来源 | 未证实的接口不得标记为已支持，受影响路径不进入发布 |
| 1 | 在临时用户目录依次运行 `jsa init`、`jsa assets list`、`jsa inspect disk production-01 --json` | 身份不匹配仍触发查询，或依赖本机 Python |
| 2 | 使用隔离账号验证注销、令牌到期、权限撤销、同步中断 | 凭据进入日志、YAML、SQLite 或 Agent 数据 |
| 3 | 逐项覆盖设计第 4 节权限表，非法参数在远程操作前拒绝 | 非交互可提升权限或确认可跨目标复用 |
| 4 | 模拟关闭终端、重复回调、任务取消、服务中断和电脑重启 | 重复执行、跨用户读取或重启后重放 |
| 5 | 对四类客户端分别记录版本、检测路径、安装、调用、卸载证据 | 客户端原有配置受损或 MCP 暴露禁用工具 |
| 6 | Windows、macOS、Linux 各 amd64 和 arm64 运行 version、doctor 及首次巡检，逐渠道记录新装、升级及损坏包测试 | 只完成交叉编译却没有原生证据，或签名、校验不符合渠道声明 |
| 7 | 按 `v1.0.0-beta.1`、`v1.0.0-rc.1`、`v1.0.0` 顺序评审候选结果 | 包名、证书、权限、实际平台覆盖或公开发布授权尚未落实 |

## 覆盖复核

| 设计章节 | 任务编号 |
| --- | --- |
| 1 用户目标、首次巡检与旧版边界 | 05–07、24 |
| 2 进程与模块 | 01、03、04、14–20 |
| 3 命令、结果及退出码 | 04–07、09–10、12–20 |
| 4 配置、凭据与授权 | 05–14 |
| 5 验证与任务恢复 | 11、15–18 |
| 6 Agent 接入 | 19–20 |
| 7 分发与版本 | 21–24 |
| 8 阶段验收、9 实例差异 | 01–03、21–24 及上表 |

完成每一阶段时记录提交、执行命令、通过和失败用例、缺失条件及下一阶段依赖。只有实测结果可勾选，发布前单独核实外部操作授权。
