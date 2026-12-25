# JumpServer v3 连接验证记录

本次只使用 Windows 本机的 TLS 和 SSH 模拟服务、内存凭据库。未连接真实 JumpServer、资产或系统密钥环。下列行为按 v3.10.12 源码设计，部署前需对照目标实例的 /api/docs/ 验收。

## 已验证

- `go test ./internal/remote` 和 `go vet ./internal/remote` 通过。
- 三种 API 登录均核对当前用户名。模拟密码登录覆盖会话 Cookie 和 OTP 验证，Access Key 仅断言签名头存在，未用服务端验证签名。手动 Token 使用 Bearer。
- 模拟资产列表包含两页。客户端按已读数量请求下一页，不直接访问响应中的 next URL。每个固定授权账号独立登记，ID 由资产 ID 和账号名称组成，route 优先保存 API 账号别名，缺失时使用账号名称，account 保存 Linux 用户名。未展开动态账号。列表缺少账号时逐项读取详情，大规模实例须评估请求耗时。
- 模拟审批覆盖批准、拒绝、缺少查询地址和外部地址。仅允许同实例普通用户的票据详情路径，未知状态停止执行。没有可信查询入口时需要用户到 JumpServer 核实。登录审批未自动轮询。
- 通过本机 SSH 服务验证未提供 known_hosts 会停止、可信主机下密码连接可复用，以及模拟身份失败后会停止。测试服务检查收到的命令并模拟退出码，不运行 Linux shell。

## 部署前验收

1. 用测试账号配置 HTTPS 服务、组织、网关和管理员提供的可信主机记录。核实 Access Key 签名、OTP、短期 Token 到期、撤权、重名账号和分页详情。确认用户凭据不会跨组织或服务复用。凭据库不可写时只在当前进程保留，退出后需重新认证。
2. 用独立测试资产核实 API 连接令牌、手动 JMS- 令牌、路由用户名及系统 ssh-agent。Windows 走 OpenSSH 命名管道，其他系统使用 SSH_AUTH_SOCK。确认网关支持 SSH exec 请求及同连接多通道。仅允许交互式终端的网关尚未适配。
3. 使用 IP 地址和固定 Linux 账号。分别修改可信公钥、资产 IP 和账号，确认目标命令均未执行。身份校验依赖同一通道中的 id -un 和 hostname -I，不支持域名或缺少这些工具的系统。
4. 分别测试批准、拒绝、取消和超时。验证审批通过后服务端激活原连接令牌、变更命令再次确认、失败请求不重放。验证三平台凭据存取、注销、ssh-agent 和空闲断开。

## 对照资料

- [REST API 认证示例](https://docs.fit2cloud.com/jumpserver/v3/dev/rest_api)
- [登录和 MFA](https://github.com/jumpserver/jumpserver/blob/v3.10.12/apps/authentication/api/token.py)
- [授权资产字段](https://github.com/jumpserver/jumpserver/blob/v3.10.12/apps/perms/serializers/user_permission.py)
- [连接令牌和审批](https://github.com/jumpserver/jumpserver/blob/v3.10.12/apps/authentication/api/connection_token.py)
- [票据查询入口](https://github.com/jumpserver/jumpserver/blob/v3.10.12/apps/tickets/models/ticket/general.py)
