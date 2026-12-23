# GuliangIAM 安全与漏洞审查报告（上线前安全评审）

- **审查日期**：2026-12-23
- **审查性质**：只读安全审查（未修改仓库代码、未提交、未推送）
- **基线（任务指定）**：`origin/develop` 最新 tip = **`e3a221f566dfb2087c389402650d61aa7fd47a22`**（已 `git fetch origin develop` 核实；本地 `develop` 分支同 SHA）
- **实际审查对象**：将该 tip 以 `git archive` 导出至 `/tmp/iam-review` 后做静态扫描与人工审查；下文文件:行号除特别说明外均对应该快照。
- **工作区检出**：`43f4ec22900492abec31455e498849c7cb5909a0`（分支 `trae/agent-e238fab02bf11ff3`，浅克隆，无共同基线；与 tip 树差异约 1131 个文件，对应 #11→#18 的演进）。已抽样确认本报告两个关键代码级问题（S-01、S-05）在工作区当前快照同样存在且行号一致（`internal/transport/http/api/v1/auth/cas_handler.go:33`、`internal/transport/http/api/v1/sessions/chi.go:145`）。
- **审查范围**：gosec（high+medium）、govulncheck、`go list -m all`、`pnpm audit`；认证授权关键路径、越权/注入、敏感数据、限流/爆破/验证码/枚举。
- **证据目录**：`/home/trae/iam-launch-20261223/evidence/`（gosec.json、govulncheck 输出、go-mod-all.txt、两份 pnpm audit JSON）。

---

## 一、结论摘要

**未发现 Critical 级、或证据链完整的 High 级漏洞**（无 RCE、SQL 注入、跨租户拖库、认证绕过）。代码库安全成熟度明显高于一般业务系统：OAuth 重定向精确匹配、PKCE 强制 S256、令牌哈希存储、argon2id 唯一可写口令算法、信封加密 + KEK/DEK、PG RLS + 可信租户裁决、统一 SSRF 防护包与 SQL 标识符白名单等控制均有代码与测试佐证。

本次共记录 **13 项**：**Medium 4 项（S-01～S-04）、Low 7 项（S-05～S-11）、信息/待验证 2 项（S-12、S-13）**。

**对周末（2026-12-27/28）上线的总体建议**：

1. **建议上线前修复 S-01（CAS 未认证开放重定向）**：修复量极小（同源相对路径/白名单校验），位于未认证公开端点，是本次唯一可被匿名攻击者直接利用的确认问题。若周末窗口来不及发版，应在网关/WAF 层对 `casLoginUrl` 参数做外跳拦截作为临时缓解。
2. **S-02/S-03/S-04 为"认证后 + 配置依赖"的服务端请求类问题**：若周末上线面向**不可信的外部租户管理员**（租户可自助配置 MCP/Provider/AI base_url/通知），建议阻塞或至少在上线前完成：① 网络层默认拒绝出站到内网/元数据段（仅放行已知 SMTP/LDAP/Syslog 中继）；② 确认 `mcpservers:write`、`aigateway:providers`、`providers:write`、`notification-providers:write` 等权限点不对普通租户管理员开放。若本次仅内部可信运维/单租户运营，可按仓库契约登记 `contracts/registries/open-items.yaml` 后放行。
3. **S-05～S-13 不阻塞周末上线**；其中 S-13（SSO 登出与 OAuth 令牌撤销的传播语义）需在真实环境专项验证。
4. **部署基线（非代码问题，但为上线硬性前提）**：`APP_ENV=production`；设置强随机 `METRICS_SCRAPE_TOKEN`（生产缺失会拒绝启动）；配置 KMS 或妥善管理 KEK，不要使用 `ALLOW_SOFTWARE_KEK_IN_PROD=true`；按真实反代设置 `TRUSTED_PROXY_CIDRS`（默认不信任任何 XFF）；在隔离 PostgreSQL 18 库完成迁移重放与启动四场景回归（见 AGENTS.md §6）。

### 漏洞清单总表

| ID | 严重级 | 状态 | 周末上线阻塞 | 标题 | 主要位置 |
|----|--------|------|--------------|------|----------|
| S-01 | Medium | 已确认（含处理器级动态复现） | **建议阻塞/上线前修复**（或网关缓解） | CAS 登录跳转 `casLoginUrl` 开放重定向（未认证） | `internal/transport/http/api/v1/auth/cas_handler.go:33-39`；路由 `chi_protocol.go:394` |
| S-02 | Medium | 已确认（代码级）；租户可达范围需环境验证 | 条件阻塞（不可信租户管理员场景） | MCP 内网扫描为裸 TCP 拨测，绕过 SSRF 内网/元数据阻断 | `internal/app/mcpservers/intranet_scan.go:85-99,148-181`；入口 `internal/transport/http/api/v1/mcpservers/chi.go:109-127` |
| S-03 | Medium | 已确认（代码级）；部署可达性需环境验证 | 条件阻塞（建议网络出站缓解） | RADIUS/SMTP 运行时/Syslog 等非 HTTP 出站未接入 SSRF 拨号校验 | `internal/app/mfa/radius.go:101`；`internal/bootstrap/runtime_notification.go:168-188`；`internal/platform/smtpclient/client.go:60-65`；`internal/bootstrap/outbox_syslog.go:121-128`；`internal/infra/audit/syslog.go:175-184` |
| S-04 | Medium | 已确认（代码级）；菜单开放范围需环境验证 | 条件阻塞（多租户开放时） | AI Gateway upstream 默认放行环回/RFC1918 且读取环境代理 | `internal/infra/aiupstream/ssrf_client.go:36,89-107` |
| S-05 | Low | 代码链已确认；PG 可利用性疑似（RLS），MySQL 已确认 | 否（PG 主基线） | `/sessions/is-duplicated` 缺租户约束，跨租户活跃会话布尔预言机 | `internal/transport/http/api/v1/sessions/chi.go:145-162`；`internal/app/sessions/is_session_duplicated.go:11-15`；`internal/infra/postgres/sessions/sql.go:164`、`internal/infra/mysql/sessions/sql.go:155` |
| S-06 | Low | 已确认（CHANGELOG 已登记为已知边界） | 否 | `/enforcers/-/refresh-engines` 无平台管理员限制，租户管理员可全局失效 Casbin 缓存 | `internal/transport/http/api/v1/enforcers/chi.go:266-272`；`internal/app/enforcers/service.go:499-502` |
| S-07 | Low | 已确认 | 否 | HIBP 口令范围查询使用无 SSRF 防护的默认 HTTP Client | `internal/infra/hibp/range_checker.go:44-52` |
| S-08 | Low | 已确认（运维侧工具，非网络服务面） | 否 | 运维 CLI/脚本路径类与整数溢出 gosec 告警（G703/G304/G115） | `scripts/operations/backup_crypto.go:55,81,89,106,156,183,191`；`scripts/operations/archive.go:15`；`scripts/openapi-dupkeys/main.go:25` |
| S-09 | Low | 已确认（已有全局请求体墙缓解，纵深防御缺口） | 否 | 10 处 `ParseMultipartForm` 未见处理器级 `MaxBytesReader`（G120） | `internal/transport/http/api/v1/users/chi_import.go:72,102,132`、`chi_identity_documents.go:25`、`chi_faceids.go:28`、`roles/chi.go:149`、`resources/chi.go:180`、`permissions/chi.go:281`、`groups/chi.go:153`、`enforcers/chi.go:324` |
| S-10 | Low | 已确认（生产有 fail-fast 兜底） | 否（须确认生产配置与网关） | ops/pprof token 非常量时间比较；非生产空 token 时 fail-open | `internal/platform/middleware/metrics_token.go:24-49`；生产强制 `internal/platform/config/validate.go:84-85` |
| S-11 | 信息 | 已确认（协议兼容/只读历史格式） | 否 | MD5/SHA1 弱原语告警均为协议要求或历史口令只读校验 | 见 §4.3 清单 |
| S-12 | Low/疑似 | 疑似，需动态验证 | 否 | SAML 响应验签前 XML 解析，未见显式实体扩展/深度限制（经典 XXE 不成立） | `internal/app/auth/saml_sp.go:226,488,510` |
| S-13 | Medium?/疑似 | 疑似，需环境验证 | 否（上线后首轮验证） | SSO 登出仅撤销会话，未发现按 SID 级联撤销已签发 OAuth access/refresh token 的代码 | `internal/app/auth/logout.go:18-85`；令牌仓储 `internal/infra/postgres/tokens/repository.go` |

---

## 二、漏洞详情与修复建议

### S-01｜CAS 登录跳转 `casLoginUrl` 开放重定向（未认证） — Medium

- **确认程度**：**已确认**。静态链路完整，并在 `/tmp` 导出副本中以一次性 Go 测试在处理器级动态复现（测试文件运行后已删除，未触碰仓库）。
- **位置**：
  - `internal/transport/http/api/v1/auth/cas_handler.go:25-40`

    ```go
    func (h Handler) CasLoginRedirect(w http.ResponseWriter, r *http.Request) {
        serviceURL := r.URL.Query().Get("service")
        ...
        casLoginURL := r.URL.Query().Get("casLoginUrl") // 完全用户可控
        if casLoginURL == "" { casLoginURL = "/api/v1/auth/login" }
        redirectURL := fmt.Sprintf("%s?service=%s", casLoginURL, url.QueryEscape(serviceURL))
        http.Redirect(w, r, redirectURL, http.StatusFound) // 无 scheme/host 校验
    }
    ```

  - 路由：`internal/transport/http/api/v1/auth/chi_protocol.go:394` → `router.Get("/cas/login", handler.CasLoginRedirect)`，完整路径 `GET /api/v1/auth/cas/login`（`contracts/registries/routes` 对应 `routes.go:525`）。
  - 公开可达：CAS 前缀在 PEP 公开白名单内（`internal/transport/http/api/v1/auth/auth_paths.go:236` `strings.HasPrefix(path, "/cas/")`、`:293`、`:552`；契约测试 `internal/bootstrap/public_whitelist_contract_test.go:117`）。
- **复现（处理器级实测输出）**：

  ```text
  GET /api/v1/auth/cas/login?service=https%3A%2F%2Fapp.example%2Fcb
      &casLoginUrl=https%3A%2F%2Fevil.example%2Fphish
  → 302 Location: https://evil.example/phish?service=https%3A%2F%2Fapp.example%2Fcb

  GET /api/v1/auth/cas/login?service=x&casLoginUrl=//evil.example
  → 302 Location: //evil.example?service=x
  ```

  即绝对外域 URL 与协议相对 URL（`//host`）均被接受；现有测试 `TestCasLoginRedirect_CustomCasLoginURL`（`cas_extra_test.go:87-91`）只覆盖了相对路径 `/custom-login`，未覆盖外域。
- **影响**：
  - 可信 IAM 域名被用作钓鱼/跳转跳板（邮件/即时消息中的链接看起来属于企业 IAM 域名）；可与 CAS `service` 参数、OAuth 流程组合实施令牌/票据钓鱼的上游牵引。
  - 当前响应只追加攻击者可控的 `service`，**不携带**会话令牌或票据，故未评为 High。
- **修复建议**：
  1. 首选：删除 `casLoginUrl` 这个客户端可控参数，CAS 登录入口固定为配置/同应用内登录页；
  2. 若确需支持，仅允许以单个 `/` 开头的同源相对路径（拒绝 `//`、`/\`、带 scheme、userinfo、反斜杠变体），或复用 `internal/domain/applications/redirect_uri.go` 的精确匹配思路，对平台配置的 CAS IdP 地址做白名单精确匹配；
  3. 补充外域/协议相对/反斜杠/编码绕过的表驱动测试。
- **是否阻塞周末上线**：**建议上线前修复**（改动 < 1 个文件 + 测试）。若无法发版，在边缘网关/WAF 对该端点 query 中的 `casLoginUrl` 增加外跳拦截（仅允许同源路径）作为临时缓解。

---

### S-02｜MCP 内网扫描为裸 TCP 拨测，绕过 SSRF 统一防护 — Medium

- **确认程度**：**已确认（代码级）**。权限到真实租户角色的映射、菜单是否对租户开放需在运行环境验证。
- **位置**：`internal/app/mcpservers/intranet_scan.go:85-99`

  ```go
  dialer := &net.Dialer{Timeout: 3 * time.Second}
  conn, err := dialer.DialContext(ctx, "tcp", addr) // 无任何 IP 分类/阻断
  ```

  入参校验只限制 CIDR 大小、端口与总数（`intranet_scan.go:148-181`），**不限制网段**；开放端口在 `:110-113` 回显为 `http://ip:port`，并在 `:117-138` 自动创建为**启用状态**的 MCP server。同文件 `IsMcpEndpoint`（`:240-253`）虽使用带 allowlist 的 `ssrf.NamedHTTPClient(...)`，但扫描主流程不经过它；`internal/platform/ssrf/allowlist_registry.go:50-60,128-133` 的"169.254.0.0/16 始终阻断"只对走 ssrf client 的 HTTP 生效。
- **入口/权限**：`POST /api/v1/mcp-servers/sync-intranet`，`internal/transport/http/api/v1/mcpservers/chi.go:109-127`；OpenAPI 登记权限 `mcpservers:write`（`openapi/openapi.yaml:8599`），租户取自可信上下文。
- **复现思路（请仅在隔离授权环境验证，勿打生产元数据地址）**：
  1. 在隔离机本机起一个 HTTP 监听端口；
  2. 持 `mcpservers:write` 令牌调用 `POST /api/v1/mcp-servers/sync-intranet`，body `{"cidrs":["127.0.0.1/32"],"ports":[<监听端口>,5432]}`；
  3. 观察响应 `discovered` 中开放端口、耗时差异，以及 MCP server 列表被自动写入；
  4. 再以 `169.254.169.254/32`（云环境）验证 dial 层无阻断（端口存活 oracle）。
- **影响**：认证租户管理员可令服务端对任意 IPv4（环回、RFC1918、链路本地/云元数据、`0.0.0.0/8` 乃至公网）做 TCP connect 扫描，构成内网/元数据端口探测 oracle，并污染 MCP server 配置。进一步读取响应内容被后续 MCP HTTP 调用的严格 ssrf client 阻断（`internal/infra/mcp/proxy.go:49,108`），未见直接内容外泄，故定 Medium。
- **修复建议**：拨测前统一经 `ssrf.SafeDialContext`（或显式 `ssrf.IsSafeIP` + 命名 allowlist），把元数据段硬阻断下沉到 dial 层；CIDR 入参默认限定私有段并拒绝环回/链路本地；扫描发现的端点不要自动以 `IsEnabled:true` 注册，改为人工确认。
- **是否阻塞周末上线**：若该权限面向**不可信外部租户管理员**开放，建议阻塞或上线前加 dial 层阻断；若仅内部可信运维使用，可登记开放项并在网络层限制出站。

---

### S-03｜RADIUS / 运行时 SMTP / Syslog 等非 HTTP 出站未接入 SSRF 拨号校验 — Medium

- **确认程度**：**已确认（代码级）**；这些配置入口的实际授权角色与生产网络可达性需环境验证。
- **位置（三类 sink）**：
  1. **RADIUS（UDP）**：`internal/app/mfa/radius.go:101` `radius.Exchange(ctx, packet, net.JoinHostPort(config.Host, ...))`，host 来自租户 MFA provider 配置（`radius.go:44-55`）；配置入口 `/api/v1/providers` 与 `/providers/{id}/test-connection`（权限 `providers:write`，`internal/transport/http/api/v1/providers/routes.go:20,83-86`），真实报文在用户触发 RADIUS 登录时发出。
  2. **SMTP 运行时发送**：`internal/bootstrap/runtime_notification.go:168-188` 从通知 provider 元数据取 host/port 构造 `NewSMTPSender` → `internal/infra/messaging/smtp_sender.go:13,30` → `internal/platform/smtpclient/client.go:60-65`（裸 `net.Dialer`）。连接测试路径有 ssrf 策略，但代码注释明确承认 *"This policy is scoped to the administrator-triggered connection test; mail sending is unchanged"*（`internal/app/providers/test_connection.go:18-27`）。配置入口 `POST /api/v1/notification-providers`（`internal/transport/http/api/v1/notificationproviders/chi.go:40-59`）。
  3. **审计 Syslog（UDP/TCP/TLS）**：`internal/bootstrap/outbox_syslog.go:121-128` 使用 `provider.Host/Port/SubType` → `internal/infra/audit/syslog.go:175-184` 裸 `dialer.DialContext` / `tls.DialWithDialer`。
- **影响**：认证租户管理员可令服务器向内网/元数据 IP 发起 TCP/UDP 连接，借错误与时延形成主机/端口探测，并向开放服务投递部分可控报文（SMTP EHLO/AUTH、Syslog 审计行、RADIUS 用户名属性）。响应通常不直接回读，定 Medium。
- **修复建议**：TCP 类统一改用 `ssrf.SafeDialContext`；为 UDP 增加"解析→逐 IP 校验→直拨已校验 IP"辅助；运行时发送与连接测试采用同一策略；内网中继需求走命名 allowlist + 显式环境开关（参照 SCIM 的 `SCIM_ALLOW_PRIVATE_TARGETS`，`internal/outbound/scim/client.go:145-147`）。
- **是否阻塞周末上线**：建议**上线前在网络层设置出站默认拒绝**（仅放行已知内网 SMTP/LDAP/Syslog/RADIUS 中继与必要公网 SaaS），作为不发版的缓解；代码修复可排期。

---

### S-04｜AI Gateway upstream 默认放行环回与 RFC1918，并读取环境代理 — Medium

- **确认程度**：**已确认（代码级）**；AI 网关菜单/权限是否对普通租户开放需环境验证。
- **位置**：`internal/infra/aiupstream/ssrf_client.go:89-107`（`ip.IsLoopback()`、`ip.IsPrivate()` 一律允许）、`:36` `Proxy: http.ProxyFromEnvironment`；直拨路径本身正确复用"校验后直拨 IP"防 rebinding（`:72-84`）。
- **入口**：`POST/PATCH /api/v1/ai/providers`、`POST /{id}/test`（权限 `aigateway:providers`，`internal/transport/http/api/v1/aigateway/routes.go:12-17`），`base_url` 为租户管理字段；健康探测复用同一 client（`internal/app/aigateway/health_probe_worker.go`）。
- **影响**：租户 AI 管理员可令服务器向 `127/8`、`10/8`、`172.16/12`、`192.168/16` 任意端口发起 POST（JSON body 部分可控、可能携带该 provider 密钥），测试接口的错误回显可形成内网 HTTP 交互/探测。`169.254/16` 因 `IsGlobalUnicast()==false` 被阻断。代理模式下目的端校验依赖出站代理（`ProxyFromEnvironment`），需运维确认代理侧策略。
- **修复建议**：默认严格（环回/私网不放行），私网放行改为显式部署开关 + 在 `ssrf/allowlist_registry.go` 注册最小网段；明确代理环境下的目的端安全责任；对 `base_url` 增加仅允许 https 与主机名白名单的选项。
- **是否阻塞周末上线**：若 AI 网关对外部租户开放自助配置，建议阻塞或先以网络隔离缓解；内部可信运营可登记开放项。

---

### S-05｜`/sessions/is-duplicated` 缺租户约束（跨租户布尔预言机） — Low

- **确认程度**：代码链**已确认**；PostgreSQL 上的实际可利用性为**疑似**（FORCE RLS + 事务 GUC 可能兜底，且该读不在事务内，可能表现为功能失效/空集）；**MySQL 方言无 RLS，跨租户成立**（仓库契约中 MySQL 为独立方言且受 OPEN-API-105/106 能力边界约束）。
- **位置**：
  - `internal/transport/http/api/v1/sessions/chi.go:145-162`：闭包直接取 body `userId` 调 `handler.IsDuplicated(ctx, req.UserID, req.CurrentSessionID)`，未取 `TrustedOrganizationID`；同文件 `force-logout`（`:184` 起）有正确的 `trustedOrgID`，属遗漏而非设计。
  - `internal/app/sessions/is_session_duplicated.go:11-15`：`ListQuery{Page:1,PageSize:10,UserID:userID,ActiveOnly:&activeOnly}`，`OrganizationID` 为空。
  - SQL "空 org = 全部租户"：PG `internal/infra/postgres/sessions/sql.go:164` `WHERE ($1 = '' OR u.organization_id::text = $1)`；MySQL `internal/infra/mysql/sessions/sql.go:155` `WHERE (? = '' OR u.organization_id = ?)`。
  - PG RLS：`db/postgresql/V1__guliangiam_schema_init.sql:2613-2614`（sessions 表 FORCE ROW LEVEL SECURITY）、`internal/platform/db/rls.go:78-88`、GUC 仅在事务内注入（`internal/infra/postgres/uow/uow.go:644-648`）。
- **复现思路（隔离库，分别用 app DSN 与 MySQL DSN）**：持 `sessions:read` 的租户 A 令牌，`POST /api/v1/sessions/is-duplicated` body 填租户 B 用户 UUID，对比 `duplicated` 布尔返回；再以不存在 UUID 对照。
- **影响**：在 MySQL 部署或 PG 角色具 BYPASSRLS/AfterConnect 接线变化时，构成跨租户活跃会话状态枚举（需先掌握 UUID；不返回会话内容）。
- **修复建议**：闭包内取 `orgID := authtransport.TrustedOrganizationID(r, "")` 传入 `ListQuery.OrganizationID`，或将该端点限制为调用者本人；补 MySQL 跨租户负向测试；中期把"管理面查询 org 必非空"下沉为 querykit/仓储类型约束（同类"空 org=全部"谓词还见于 `records/sql.go:15` 等，依赖入口纪律）。
- **是否阻塞周末上线**：**否**（PostgreSQL 18 主基线有 RLS 兜底；MySQL 非本次上线主基线）。

---

### S-06｜`/enforcers/-/refresh-engines` 缺少平台管理员限制 — Low

- **确认程度**：已确认；`CHANGELOG.md:1181`（V4.321）明确将其记载为已知边界。
- **位置**：`internal/transport/http/api/v1/enforcers/chi.go:266-272` → `internal/app/enforcers/service.go:499-502` `s.CasbinManager.InvalidateAll()`；权限点 `enforcers:write`（`enforcers/routes.go:139-146`）。同模块其他 `{id}` 端点均做 trustedOrg 作用域，唯独此全局动作无 org/平台校验。
- **影响**：任何持 `enforcers:write` 的租户管理员可使**全实例** Casbin 引擎缓存失效，造成跨租户缓存击穿/CPU 抖动（可用性轻微影响）；不能读取或改写策略。
- **修复建议**：加 `auth.RequireAllScopePlatformAdmin`（对照 `internal/transport/http/api/v1/platformadmins/chi.go:15-20`）或独立平台权限点并补审计。
- **是否阻塞**：否。

---

### S-07｜HIBP 口令范围查询使用无 SSRF 防护的默认 Client — Low

- **位置**：`internal/infra/hibp/range_checker.go:44-52`（`&http.Client{Timeout: timeout}`，默认 Transport、默认跟随重定向）。
- **确认程度**：已确认。BaseURL 来自部署环境变量 `PasswordBreachCheckBaseURL`（`internal/platform/config/env_security.go:149-151`），**非租户可控**，仅在运维误配或环境被控制时变为内网 GET 探测（路径固定为 5 位 hash 前缀）。
- **修复建议**：替换为 `ssrf.SafeHTTPClient`（固定公网 HIBP 端点时可加主机名白名单）。
- **是否阻塞**：否。

---

### S-08｜运维脚本路径/整数类 gosec 告警（非网络服务面） — Low

- **位置与说明**：
  - `scripts/operations/backup_crypto.go:55,81,89,156,183`（G304/G703：`os.Open/OpenFile/Remove` 使用变量路径）、`:106`（G115：int→uint32 转换溢出）、`:191`（G703 `os.Remove`）；
  - `scripts/operations/archive.go:15`（G304/G703）；
  - `scripts/openapi-dupkeys/main.go:25`（G703 `os.ReadFile`）；
  - `scripts/tests/testdata/goroutine_scan.go:21,30,60` 为测试夹具（非生产代码）。
- **确认程度**：已确认。这些是**运维 CLI/本地工具**，路径参数本就由执行运维的用户提供，不构成远程攻击面；`backup_crypto.go:106` 的转换溢出仅在超大分块参数下可能产生错误长度，建议加范围校验。
- **修复建议**：备份/归档工具对目标根目录做 `filepath.Clean` + 允许目录约束与符号链接评估（产品内文件存储 `internal/infra/storage/local_storage.go:30-95` 已有同类 `safePath` 逃逸校验，可复用思路）；为 G115 加上下界/溢出检查。
- **是否阻塞**：否。

---

### S-09｜multipart 解析缺少处理器级显式体积约束（G120） — Low

- **位置（10 处）**：`users/chi_import.go:72,102,132`、`users/chi_identity_documents.go:25`、`users/chi_faceids.go:28`、`roles/chi.go:149`、`resources/chi.go:180`、`permissions/chi.go:281`、`groups/chi.go:153`、`enforcers/chi.go:324`。
- **缓解事实（已核实）**：全局请求体墙在 `internal/bootstrap/chi.go:187` 以 `http.MaxBytesReader(w, r.Body, requestBodyLimit(r.URL.Path))` 包装，默认 1 MiB、仅白名单上传路径放宽（`chi.go:104` 注释与 `requestBodyLimit`）；超限由统一错误映射为 413（`internal/transport/http/route/http.go:56,135`）。因此不存在完全无界的请求体。
- **残余风险**：`ParseMultipartForm(maxMemory)` 的内存/临时盘语义依赖全局墙的路径白名单配置正确；处理器自身缺一道显式约束，属于纵深防御缺口与 gosec 持续告警。
- **修复建议**：各上传处理器在 ParseMultipartForm 前再包一层与业务匹配的 `MaxBytesReader` 并传入合理 `maxMemory`；将 gosec 抑制改为带理由的基线登记而非默认忽略。
- **是否阻塞**：否。

---

### S-10｜ops/pprof 令牌比较与非生产 fail-open — Low

- **位置**：`internal/platform/middleware/metrics_token.go:27-49`：`METRICS_SCRAPE_TOKEN` 为空时放行并回 `X-Warning` 头；令牌比较使用普通 `!=`（`:45`）。pprof 与 `/metrics`、`/readyz` 同组（`internal/bootstrap/chi.go:644-689`）。
- **缓解事实（已核实）**：**生产环境缺失该变量会拒绝启动**（`internal/platform/config/validate.go:84-85`，`contracts/registries/env.yaml:1292-1295` 标注 required: production）。因此生产部署只要遵循配置契约，pprof 即受令牌保护；比较时长在网络侧难以利用，仍建议常量时间比较。
- **残余风险**：staging/演示/个人环境若留空且端口经网关暴露，`/debug/pprof/`（含 heap/goroutine/profile，可能含敏感内存数据；`?seconds=` CPU 采样可造成轻微负载）将无鉴权可达。
- **修复建议**：改用 `subtle.ConstantTimeCompare`；所有可达网络的环境（含 staging）设置令牌；网关默认不转发 `/debug/pprof/*` 与 `/metrics`。
- **是否阻塞**：否（上线前确认生产环境变量与网关规则即可）。

---

### S-11｜MD5/SHA1 等弱原语告警（协议兼容/历史只读） — 信息

gosec 报告 G401（9）/G501（8）/G505（5）共 22 项弱密码学告警，人工归类如下，**均非"用弱哈希保护新口令"**：

- **协议标准要求**：`internal/platform/radiusauth/message_authenticator.go:7`（RADIUS RFC 2869 Message-Authenticator 强制 HMAC-MD5）；
- **第三方厂商签名兼容**：`internal/infra/payment/gc.go:6,109`、`internal/infra/messaging/sms_unisms.go:5,76`、`sms_smsbao.go:5,99`、`internal/infra/captcha/netease_yidun_provider.go:5,126`、`baidu_captcha_provider.go:133`、`internal/infra/idv/aliyun_idv.go:6`、`internal/infra/faceid/aliyun_verifier.go:7`、`internal/app/providers/alibaba_sms_probe.go:7`（各家旧版 OpenAPI 签名规定 HMAC-SHA1/MD5）；
- **安全产品自身协议**：`internal/infra/hibp/range_checker.go:9,59`（HIBP k-anonymity 模型要求发送 SHA1 前缀，不传输完整哈希）；
- **历史口令格式（只读验证）**：`internal/infra/cred/md5.go:4,22,28`、`cred/md5-user-salt.go:18,26`。已核实新口令写入唯一允许 `argon2id`（`internal/domain/users/credentials.go:12-24` `validPasswordAlgorithms = ["argon2id"]`）；登录验证的算法映射 `localPasswordVerificationAlgorithm` 仅接受 `argon2id` 与只读历史格式 `bcrypt/pbkdf2-salt/sha256-salt/sha512-salt`（`credentials.go:26-31,130-139`），**`md5-salt` 与 `plain` 不在接受列表，登录路径 fail-closed**；验证成功后立即以 argon2id 重写（`password_change.go:160-168`）。`cred.GetCredManager("plain"|"md5-salt")`（`cred/manager.go:22-41`）当前仅测试与工厂可触达，建议确认无导入/迁移作业外的调用方，并考虑将 `plain` 管理器移出生产二进制或加显式编译标签。
- **是否阻塞**：否。

---

### S-12｜SAML 验签前 XML 解析的实体扩展面 — Low / 疑似需动态验证

- **位置**：`internal/app/auth/saml_sp.go:226`（ACS 响应 `xml.Unmarshal`）、`:488`（管理员粘贴 metadata）、`:510`（`xml.NewDecoder` 预扫描签名）；gosec G705 另在 `internal/transport/http/api/v1/saml/chi.go:102,158,227,246,334` 与 `cas/chi.go:220`、`wellknown/chi.go:205`、`aigateway/handler_gateway.go:348` 报 XSS taint。
- **研判**：Go 标准库 `encoding/xml` **默认不解析外部实体**，全文件未见自定义 Entity resolver，经典 XXE（读文件/SSRF）不成立；gosec G705 各点经抽查均为：写 `application/samlmetadata+xml`/`text/xml`（非 HTML，`saml/chi.go:100,156,225,244`）、经 `escapeHTML` 上下文转义的自动提交表单（`postSamlResponse`，`saml/chi.go:320-334`，destination 来自应用层校验后的 ACS URL）、或 SSE 内部事件名常量（`aigateway/handler_gateway.go:342-352`），**判为误报**。
- **残余风险**：未见显式限制内部 DTD 实体扩展/元素深度，理论上存在 billion-laughs 类 CPU/内存消耗；全局 1 MiB 请求体墙覆盖该 POST 面，已显著缓解。
- **建议（需环境验证）**：在隔离环境用实体膨胀样本实测 ACS 端点的 CPU/内存与 413/超时行为；必要时使用带实体/深度限制的解码预设；确认 ACS 端点的认证前可达性与限流。
- **是否阻塞**：否。

---

### S-13｜SSO 登出与 OAuth 令牌撤销的传播语义待验证 — 疑似（潜在 Medium）

- **位置/事实**：`internal/app/auth/logout.go:18-85` 的登出事务只做 `Sessions().Revoke(sessionID)`、审计与 SSF 撤销事件 Outbox，事务外 best-effort 做供应商登出与 back-channel logout 通知；**未发现** 按 SSO 会话/SID 批量撤销 access/refresh token 的调用（全仓未检索到 `RevokeBySession` 类方法；令牌以 SHA-256 哈希存储，见 `internal/platform/crypto/token_hash.go:14-23`，撤销走 `internal/app/auth/token_revocation.go:98-123` 的按令牌哈希路径）。授权码层会绑定 `Sid`（`internal/app/auth/authorization_code.go:41-67`），但令牌签发后是否在自省/鉴权时回查 SSO 会话状态，本次静态审查未完整追平。
- **风险假设（需动态证实/证伪）**：若 refresh token 为长有效期且不随 SSO 登出撤销，则公共终端登出后，已被窃取/已签发的 refresh token 在过期前仍可换新；access token 在 TTL 内亦可能继续可用。系统已具备 `/oauth/revoke`、令牌哈希存储、SSF CAEP 事件与 back-channel logout，语义上可能设计为"由客户端/RP 主动撤销 + 短 TTL"，需确认产品文档与实测。
- **验证步骤（隔离环境）**：
  1. 密码登录 + 授权码流程取得 access/refresh token；
  2. 调 `/api/v1/auth/logout`（携带会话 Cookie）；
  3. 立即用原 access token 调受保护 API、用 refresh token 调 token endpoint，记录是否仍成功及持续时长；
  4. 重复"修改密码/管理员踢出会话/关闭账号"路径，确认撤销传播。
- **修复建议（若实测确认不撤销且产品要求统一登出）**：为令牌行增加 `session_id/sid` 索引，登出事务内批量撤销该会话的 refresh token（access token 维持短 TTL 或加入撤销名单/内省回查）；明确并文档化 OP 登出对 OAuth 令牌的语义。
- **是否阻塞**：**不阻塞本次周末上线**（属语义确认/加固项），但建议上线后第一个迭代优先验证；若实测发现 refresh token 长期有效且完全无撤销传播，应升级为 High 并在上线前重新评估。

---

## 三、依赖漏洞扫描结果

### 3.1 gosec（high+medium，confidence medium+；排除 web/、docs-archive/）

- 命令：`gosec -severity medium -confidence medium -fmt json ./...`（完整 JSON：`evidence/gosec.json`）。
- 结果：**86 项**（severity：HIGH 12 / MEDIUM 74；confidence：HIGH 81 / MEDIUM 5）。规则分布：

  | 规则 | 数量 | 人工研判 |
  |------|------|----------|
  | G304 文件路径变量 | 12 | 多数为运维 CLI（S-08）；服务端 `mtls/fingerprint.go:32`、`jwks/keyring.go:69` 读的是**配置/运维指定的证书密钥路径**，`storage/local_storage.go:118,185` 为服务端管理的对象键（有 `safePath` 逃逸校验），`cmd/audit-export` 为离线 CLI——均非用户输入直达 |
  | G703 路径穿越 taint | 11 | 全部在 `scripts/`（含 3 个测试夹具），见 S-08 |
  | G120 无界 multipart | 10 | 有全局 MaxBytesReader 墙缓解，见 S-09 |
  | G401 弱加密原语 | 9 | 协议兼容/历史只读，见 S-11 |
  | G705 XSS taint | 8 | 抽查为 XML/转义表单/SSE 常量，误报，见 S-12 |
  | G501/G505 黑名单 MD5/SHA1 import | 13 | 协议兼容/历史只读，见 S-11 |
  | G124 Cookie 属性 | 7 | **误报**：`cookie.go:80-105,197-203` 与 `chi_remember_me.go:129-150` 均显式 HttpOnly、Secure 随生产开关、SameSite=Strict（生产 `__Host-`/`__Secure-` 前缀）；CSRF cookie 为 Double-Submit 设计需要 JS 可读（`csrf.go:129` 有 nolint 说明） |
  | G710 开放重定向 taint | 6 | **1 项属实（S-01，`cas_handler.go:39`）**；其余经核实为固定同源路径拼接（`records/chi.go:173-181`、`auth/chi_protocol.go:200-209`）、应用层校验后的目标（`saml/chi.go:86,314`）、或服务端制品配置的下载地址（`system/handler_cli.go:37`，非请求参数直控） |
  | G125 `url.JoinPath` 元素可能穿越 | 3 | `internal/infra/aiupstream/{openai_compat,gemini,anthropic}.go`（`:280/:201/:172`）：路径段来自模型/API 版本等租户可影响字段时可能改变上游路径，但 host 固定为配置的 `base_url`，不能跨主机；建议对 path segment 做 `url.PathEscape`/白名单，Low |
  | G202 SQL 拼接 | 2 | **误报**：`mysql/outbox/sql.go:34-43` 为反引号常量表名片段；`mysql/casbin/groupings.go:38-39` 为 `placeholders(n)` 生成 `?` 占位符，ID 全部参数绑定 |
  | G301/G306 目录/文件权限 | 3 | `storage/local_storage.go:103,107,182` 本地对象存储落盘权限（0750/0600 建议值），属部署加固项，Low |
  | G115 整数转换溢出 | 1 | 运维备份工具，S-08 |
  | G117 密钥字段 JSON tag | 1 | `internal/infra/syncer/google_syncer.go:88` 结构体字段 `ClientSecret` 的序列化标签匹配（告警规则提示）；需确认该结构体不会被直接写入对外响应（现有公开投影使用独立 Response DTO），建议复核，Low |

- **12 项 HIGH severity 全部位于 `scripts/` 运维工具或测试夹具**，服务端进程无 HIGH severity gosec 命中。

### 3.2 govulncheck（如实记录工具链问题与最终结果）

- 工具：`golang.org/x/vuln/cmd/govulncheck v1.11.0`（`/home/trae/go/bin/govulncheck`，构建自 go1.27.5），漏洞库 `https://vuln.go.dev`。
- **首次运行（默认 `PATH` 中的 `/usr/local/bin/go` 包装器，GOTOOLCHAIN=auto 会选用缓存的 `golang.org/toolchain@v0.0.1-go1.27.5`）失败**，报标准库加载/类型检查错误，例如：
  - `internal/poll/splice_linux.go:237 ... requires go1.27 or later`
  - `net/url/url.go:1348: new(*u) requires go1.26 or later`
  - `math/rand/v2/rand.go:213: generic method requires go1.27 or later`

  这是 govulncheck 包加载链与自动切换的 go1.27.5 工具链之间的**工具链/语言版本匹配问题**，并非项目代码漏洞，也**不能据此给出"有/无漏洞"结论**。
- **处置**：将匹配的工具链目录前置到 PATH（`/home/trae/.cache/go-mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64/bin`）后，在 `/tmp/iam-review` 重跑 `govulncheck ./...`，**退出码 0，输出 `No vulnerabilities found.`**（完整输出：`evidence/govulncheck3.txt`；错误输出为空）。
- 口径说明：govulncheck 源模式报告**调用可达**的已知漏洞；未对 637 个模块逐一做人工 CVE 比对。关键直接依赖版本较新：`golang.org/x/crypto v0.60.0`、`x/net v0.64.0`、`x/text v0.44.0`、`x/oauth2 v0.38.0`、`github.com/golang-jwt/jwt/v5 v5.3.1`（另有 v4.5.2 间接）、`github.com/go-jose/go-jose/v4 v4.1.9`、`github.com/jackc/pgx/v5 v5.13.0`、`github.com/go-sql-driver/mysql v1.10.2`、`github.com/redis/go-redis/v9 v9.23.0`。
- 若 CI 中复现首次的工具链报错，建议在扫描作业固定 `GOTOOLCHAIN=go1.27.5` 并使用与 `go.mod` 同版本的 Go 镜像。

### 3.3 `go list -m all`

- 成功，共 **637 行模块清单**：`evidence/go-mod-all.txt`。该清单用于依赖盘点；已知漏洞结论以 §3.2 govulncheck 为准。

### 3.4 `pnpm audit`

- `web/`（生产+开发依赖，metadata：dependencies 427 / devDependencies 429 / optional 178 / **total 951**）：`pnpm audit --audit-level=low --json` → **info/low/moderate/high/critical 全部为 0**（`evidence/pnpm-audit-all.json`；`--prod` 结果同为 0，`evidence/pnpm-audit-prod.json`）。
- 仓库根目录（semantic-release 等工程工具链 lockfile）`pnpm audit` 同样为 **0**。
- 说明：audit 结果依赖 npm advisory 源在审查环境的可达性；本次返回结构完整（含 metadata 与空 vulnerabilities），可确认不是网络失败导致的空结果。建议上线流水线保留 `pnpm audit --prod` 门禁并留存日志。

---

## 四、手工审查：认证与授权关键路径

### 4.1 OAuth2/OIDC：state / nonce / PKCE / 重定向

- **重定向 URI（确认安全）**：`internal/domain/applications/redirect_uri.go:45-70` `MatchRedirectURI` 为**全字符串精确匹配**；无通配/正则/后缀/子串匹配，注册集合为空时拒绝一切（文件注释明确记录并取代了历史上"通配任意深度子域"与"空集合即开放重定向"两个旧实现）；仅允许 https 与 RFC 8252 环回 IP 字面量 `127.0.0.1`/`::1`（拒绝 `localhost` 主机名），环回端口可变但路径/query 仍精确比较；注册写入侧 `ValidateRedirectURI`（`:77-131`）拒绝 `*`、fragment、userinfo、非 https。授权入口 `internal/app/auth/authorize.go:171-172` 不匹配即 `InvalidArgument`；错误不重定向到未校验 redirect_uri（`chi_protocol.go:215-218` 注释与实现一致）。
- **PKCE（确认安全）**：授权码创建强制 `codeChallenge` 且方法必须为 `S256`（`internal/app/auth/authorization_code.go:13-28,69-128`），`plain` 无效；`code_verifier` 长度在请求层校验（`internal/transport/http/api/v1/auth/request_oauth2.go:49-87`）。
- **社交/通用 OIDC 的 state/nonce（确认安全）**：`internal/app/auth/social_oidc_state.go`：state 为 32 字节随机；服务端内存存储，TTL 10 分钟；`consume` 在同一临界区先删除再判过期（`:65-77`），**一次性使用、过期不可重放**；回调时校验 state 与 provider 绑定（`:151-153`）；nonce 与 PKCE verifier 保存在服务端、回调时从记录取而非信任请求参数（`:136-159`）。注意：内存态存储意味着多实例部署时社交登录需会话粘滞（可用性事项，非安全漏洞），重启会使在途登录失效（可接受）。
- **OAuth 服务器角色的 state/nonce**：第三方客户端发起的 `/authorize` 中 state 由客户端生成、服务器原样回传（`buildAuthorizationRedirectURL`，`authorize.go:228` 起），nonce 绑定进授权码/ID Token，符合 RFC；CSRF 防护由会话 + Double-Submit Cookie 与 consent 流程承担。
- **CSRF（确认安全）**：`internal/platform/middleware/csrf.go`：变更方法校验 `X-CSRF-Token` 与 `__Host-csrf`/`csrf_token` Cookie，`subtle.ConstantTimeCompare`（`:152`）；Bearer/JWT 仅在上下文已验证后豁免（`:84-87`，原始 Authorization 头本身不能绕过）；豁免谓词要求精确路径闭集（`:56-61`，令牌端点 client 认证）；生产 Cookie Secure + `__Host-` 前缀 + SameSite=Lax（CSRF cookie 需 JS 可读，与会话 cookie 的 Strict 互补）。
- **SAML**：SP-initiated ACS 要求签名 RelayState 并绑定 requestID/spEntityID/spACSURL（`internal/app/auth/saml_sp.go:186-214`）；ACS 响应表单对 destination/response/relayState 做 HTML 转义（`saml/chi.go:320-334`）；历史上的"三个可伪造头获取任意用户签名断言"认证绕过已修复并留下 fail-close 注释（`saml/chi.go:337-349`），身份只取自 SessionContext。遗留 XML 实体扩展面见 S-12。
- **CAS**：除 S-01 外，CAS logout 的 service 跳转有专门的"拒绝未验证 service 重定向"测试（`cas_extra_test.go:144`），P3 票据格式前缀门禁（`cas_handler.go:58-64`），PGT 回调经安全 HTTP client（子代理核查 `internal/app/auth/cas.go`）。

### 4.2 JWT / 客户端断言 / 令牌存储

- **private_key_jwt / client_assertion（确认安全）**：`internal/app/auth/client_assertion.go`：alg 白名单仅 `RS256/PS256/ES256`，**显式拒绝 `none` 与 `HS*`**（防 alg 混淆/HMAC 把公钥当密钥，`:310-320`）；强制 `alg`+`kid` 头（`:214-215`）；`iss`/`sub` 必须等于 client_id（`:101-103`）；`jti` 非空（`:105-107`，重放由后续 jti 存储防御）；校验 `exp`（过期拒绝、最大生命周期 + 时钟偏移，`:109-123`）、`iat` 未来偏移（`:117-122`）、`aud` 精确包含（`:124-126`、`:322-327`）；kid 必须命中**该客户端自己的** JWK 且密钥 alg 与头一致（`:157-160`），不会回退到其他客户端密钥。
- **访问/刷新令牌（确认安全）**：令牌明文仅在签发响应出现；数据库存 SHA-256 哈希（`token_exchange.go:626-635`、`internal/platform/crypto/token_hash.go`），内省/撤销按哈希查找（`token_introspection.go:43-54`、`token_revocation.go:98-123`），比较使用常量时间；refresh token 有独立唯一哈希约束（`internal/infra/postgres/tokens/repository.go:18`）。
- **会话（确认安全）**：登录成功创建**全新会话行与 SID**（`internal/app/auth/login_flow.go:510,537`），不沿用匿名会话标识，防会话固定；会话 Cookie `__Host-session`、HttpOnly、生产 Secure + SameSite=Strict（`cookie.go:75-106`）；remember-me 与 trusted-device 令牌 Cookie 同为 HttpOnly + Strict + Secure，Path 收窄到 `/api/v1/auth`（`cookie.go:158-204`、`chi_remember_me.go:125-151`）；信任设备明文仅下发一次、服务端不落明文（`cookie.go:179-181` 注释）。
- **登出与撤销传播**：会话撤销 + 审计 + SSF 撤销事件同事务提交（`logout.go:30-68`），事务外 best-effort 供应商登出与 back-channel logout（`:72-81`）；但 OAuth 令牌是否随 SSO 登出级联撤销未在静态层面追平，见 **S-13**。

### 4.3 越权 / 租户隔离 / 注入

- **租户裁决链（确认有效）**：全局中间件链 SessionContext → TenantResolution → Casbin PEP（nil/无 session/空 subject 均拒绝）→ ScopeAuthorizer → TenantFilter（`internal/bootstrap/chi.go:313-414`；`internal/transport/http/middleware/auth/auth_middleware.go:46-55,95-119`）；`TrustedOrganizationID(r, requested)` 以会话 scope 为权威，普通租户忽略 body/query 中的 org 伪造，仅 platform/system scope 接受显式目标（`internal/transport/http/api/v1/auth/context.go`）。
- **抽查的高价值域归属校验完整**：组织 `{id}` 路径参数对普通租户被忽略并钉在会话租户（`organizations/chi.go:27-42,157-224`）；B2B 路径 org 不等即 404（`b2b/chi.go:123-130`）；通知渠道删除用 `id+organization_id+user_id` 三重键（`usernotifications/chi.go:267-277`，PG `usernotifications/repository.go:244-252`、MySQL `mysql/usernotifications/repository.go:331-343`）；Token 详情仓储按 org 读 + handler 再断言归属（`tokens/chi.go:137-156,196-198`），批量 revoke 禁止空过滤（`:71-76`）；AI key 写操作先 GetByID 再比对 `OrganizationID`（`internal/app/aigateway/admin_apikey.go:137-146`）；模拟登录走 Critical 级 ScopeAuthorizer（Source/Target 双租户 + `users:impersonate` + 审计，`users/chi_relations.go:129-151`），退出模拟只能退出本人（`:178`）；平台管理员整组二次门（`platformadmins/chi.go:15-20`）；公开/跳过 Casbin 的面为精确白名单（7 条客户端协议 POST、captcha 无匿名 CRUD、支付/IDV 回调单段 provider 匹配，`auth_paths.go:30-43,57-75,142-172`）。
- **遗漏点**：S-05（is-duplicated）、S-06（全局 refresh-engines）。系统性注意：多处 SQL 保留"空 org = 全部租户"谓词（如 `records/sql.go:15`），当前靠每个 handler 调用 `TrustedOrganizationID` 的入口纪律，建议类型化下沉。
- **SQL 注入（未发现可利用点）**：列表查询统一走 `internal/infra/postgres/querykit`（表/列/ORDER BY 白名单 `sqlguard.ValidOrderByClause`、分页与过滤参数化，`querykit/query.go:34-104,159-192`、`ident.go:49-76`）；排序字段使用 API→物理列白名单映射（如 `postgres/records/repository.go:77-107`、`postgres/users/repository_list.go:150-178`）；动态 SQL 点须登记 `contracts/security/sql-injection-registry.json` 并有 `scripts/check-dynamic-sql-allowlist.py` 门禁，登记结论"无用户输入进入 SQL 文本"经抽查（含 `crypto/reencrypt_job.go:562-615` 标识符校验 + 值参数化、MySQL 两处 G202）属实。
- **路径穿越/文件（未发现可利用点）**：上传使用服务端 UUID 键 + 扩展名白名单（`internal/app/resources/upload_resource.go:135-140`）；读取侧 `cleanUploadObjectKey` 拒绝 `%/\\/NUL` 并要求固定四段双 UUID 结构（`object_read.go:249-278`）；本地存储 `safePath` 做绝对路径/`..`/符号链接逃逸校验（`internal/infra/storage/local_storage.go:30-95`）；产品代码无 zip/tar 用户包解压、无 `http.ServeFile` 直接服务用户路径。
- **模板/反序列化/命令/脚本（未发现）**：全仓（含 `cmd`、`scripts` 的非测试 Go）无 `os/exec`/`exec.Command`；仅 1 处 `html/template` 且模板为代码内常量（SAML 表单，上下文转义）；无 `encoding/gob`；YAML 仅用于内部预算配置；`cel.dev/expr`、`gopher-lua` 均为 indirect 且 `internal/` 无导入，不存在用户脚本/表达式引擎；Casbin matcher 为内置模型，策略值是数据。
- **SSRF 统一防护（总体有效，边界见 S-02～S-04、S-07）**：`internal/platform/ssrf/ssrf.go` 仅允许 http/https；阻断 RFC1918、环回、**169.254/16 云元数据**、`0/8`、CGNAT、TEST-NET、组播、保留段与 IPv6 环回/ULA/链路本地等 18 个网段（`:143-181`）；**防 DNS rebinding**：dial 前解析全部地址、任一不安全即拒，随后直拨已校验 numeric IP（`:88-101,244-246`）；重定向逐跳校验（最多 10 跳），跨源剥离敏感头；元数据段禁止进入 allowlist。62 个出站 HTTP 文件接入，覆盖 OIDC discovery/JWKS/token、OAuth2、CAS PGT、远程 JWKS、private_key_jwt `jwks_uri`、Webhook、SCIM、SSF、前后通道登出、短信/支付/IDV/FaceID/目录同步器/MCP/动作代理等；LDAP TCP 也复用 `SafeDialContext`（`internal/infra/ldap/client.go:52-57`）。主要缺口是裸 TCP/UDP 与独立 client（S-02/S-03/S-04）。

### 4.4 敏感数据与密钥管理

- **口令哈希（确认安全）**：新口令（注册、重置、邀请激活、自助改密、管理员设置、种子）一律 argon2id（`domain/users/credentials.go:12-24`；`app/users/create_user.go:179`、`reset_password.go:74`、`update_credentials.go:68`、`auth/password_reset_signup.go:241,628`、`password_change.go:163-168`）；argon2id 使用 `argon2id.DefaultParams`（`cred/argon2id.go:26-37`），bcrypt 仅用于历史校验（DefaultCost）；历史算法只读验证后即时升级；口令策略（长度/字符类/弱口令/用户名/历史 N 条）在改密事务外统一裁决（`password_change.go:138-151`），并集成 HIBP 泄露口令校验（`:153-158`）。
- **MFA secret / 证件号 / 客户端密钥（确认加密）**：TOTP secret 经字段级信封加密 + 行 AAD 密封存储（`internal/infra/postgres/users/mapper.go:14-55`，`userMfaAAD(userID)`）；证件号等历史敏感列走 V19 密封列映射（`mapper.go:66-69` 起 `LegacySealedColumn`）；平台提供 AES-256-GCM（默认）与 SM4-GCM 双算法、KEK/DEK 信封、版本化轮换、KMS 适配与重加密作业（`internal/platform/crypto/envelope.go:70-277`、`key_rotation.go`、`reencrypt_job.go`、`kms/`）；client_secret、access secret 等另有专门密封/哈希组件（`crypto/client_secret.go`、`crypto/token_hash.go`）。
- **主密钥管理（确认有生产强制）**：生产环境 + 软件 KEK 默认**拒绝启动**，仅显式 `ALLOW_SOFTWARE_KEK_IN_PROD=true` 放行并打印告警横幅（`internal/bootstrap/run.go:209-227`）；未发现硬编码的生产兜底密钥（对 `internal/platform/crypto`、`internal/bootstrap` 的 `[]byte("...")` 模式检索无命中）。
- **日志脱敏/错误泄露（总体良好）**：访问日志只记录 `r.URL.Path`/路由模式与状态码，不记录 RawQuery 与请求体（`internal/platform/middleware/access_log.go:40-102`，并有 `?token=secret` 用例约束）；平台有统一 `internal/platform/redact`（mask/query/text/error）与审计字段构造 `audit.RequestAuditFields`；错误响应经 `route.WriteError` 统一信封，panic 由 Recoverer 转换且不向前端回传堆栈；gosec 未发现错误处理中直接回显 SQL/DSN 的 high 项。建议上线前再做一次日志抽样（登录、验证码、Provider 测试、支付回调）确认无口令/验证码/密钥明文。
- **CORS/安全头（确认安全）**：CORS 白名单精确匹配，禁止任意 Origin 反射 + 凭证共存（`internal/transport/http/middleware/cors.go:20-25,153-210`）；安全头默认 `X-Frame-Options: DENY`、`X-Content-Type-Options: nosniff`、HSTS、CSP（可 Report-Only）、`Referrer-Policy`（`security_headers.go:93-128`）。

### 4.5 限流 / 暴力破解 / 验证码 / 账户枚举

- **IP 限流（确认有效，XFF 不可伪造绕过）**：`ClientIP` 仅当 TCP 对端属于 `TRUSTED_PROXY_CIDRS` 时才从右向左剥离可信代理并采信 XFF/X-Real-IP，未配置可信代理时一律用 `RemoteAddr`（`internal/platform/http/clientip.go:19-63`；`internal/platform/middleware/ratelimit.go:207-222`）。登录 **10 次/分钟/IP**、注册 5 次/分钟、验证请求 3 次/分钟、邮件/短信 **1 条/小时/IP**（`internal/transport/http/middleware/service_ip_limit.go:31-36,209-223`），超限 429 + `Retry-After`；全局限流与 WAF/IP 黑白名单在链（`internal/bootstrap/chi.go:265-285`）。
- **账户锁定（确认有效）**：默认 **5 次失败锁定 30 分钟**（`internal/app/auth/account_lockout.go:20-40`，可被组织安全策略覆盖但仅接受正数）；锁定检查在口令校验之前（`login_flow.go:74-112`），失败计数独立事务提交（`:635-657,765`），登录失败返回统一错误与剩余锁定时间（不区分"用户不存在/密码错"）。
- **验证码（确认有效）**：登录验证码为组织 opt-in，启用后 `EnforceCaptcha` **fail-close**（缺失/无效即拒，`captcha_enforce.go:40-86`），provider 由服务端按组织启用行解析，客户端不能指定弱 provider（`:10-17,51,75-79`）；验证码**投递**（短信/邮件）强制人机校验，内置 default provider 无需配置（`:22-35`）；服务端生成的挑战绑定 id 与答案（`:61-69`）。
- **账户枚举（控制良好）**：登录统一返回 `invalid username or password`（`login_helpers.go:59-61`）；忘记密码对未知组织/未知用户/无可用联系方式/验证码错误返回**相同的通用成功响应**，并执行等量的 dummy Argon2id 计算与时序收敛（`password_reset_signup.go:161-194`，注释 `:170-175`）；验证码校验前置于用户查询，避免成为账户存在性 oracle（`:197-200`）；登录前的组织/应用发现接口返回 captcha 状态等公开信息，建议确认不含用户存在性差异（列入动态抽测）。

---

## 五、未验证边界与建议的动态验证清单

1. **S-01**：建议在运行环境（网关 + 真实端口）复测三种 payload（外域、`//`、`/\` 与反斜杠/编码变体），确认边缘是否已有外跳管控。
2. **S-02/S-03/S-04**：用低权租户管理员账号实测权限映射与菜单可见性；在隔离网络验证出站默认拒绝策略；云环境用授权的元数据靶机验证 dial 阻断缺口（勿对生产元数据服务做未授权探测）。
3. **S-05**：分别用 PostgreSQL app DSN（非 BYPASSRLS）与 MySQL DSN 跑跨租户 `is-duplicated` 用例，确认 RLS 实际行为与 MySQL 泄露。
4. **S-13**：按 §2 S-13 的四步验证登录后 access/refresh token 撤销传播（含改密、管理员踢出、关闭账号）。
5. **S-12**：SAML 实体膨胀样本的资源消耗与 body limit/超时实测。
6. **部署基线核验**：生产环境变量（`APP_ENV=production`、`METRICS_SCRAPE_TOKEN`、KEK/KMS、`TRUSTED_PROXY_CIDRS`、`COOKIE_SECURE`）、网关是否暴露 `/debug/pprof`、`/metrics`、swagger/openapi 调试 UI；隔离 PG18 库执行 `verify_startup_scenarios.sh` 四场景与迁移重放。
7. **日志抽样**：登录、验证码校验、Provider 测试连接、支付/IDV 回调、AI 网关请求的日志与审计行，确认无口令、验证码、client_secret、DSN、完整手机号/证件号明文。
8. **残余代码面**：子代理对 `tickets`、`providers` secret 读取、files 导入导出等模块未逐行追踪全部仓储 SQL；建议用静态规则"空 OrganizationID 流入 List/SQL"做一次全量扫描，并把 org 非空约束类型化。

---

## 六、审查方法与可复现命令

```bash
# 基线
git fetch origin develop
git rev-parse origin/develop   # e3a221f566dfb2087c389402650d61aa7fd47a22
git archive origin/develop | tar -x -C /tmp/iam-review

# 静态扫描（证据保存于 /home/trae/iam-launch-20261223/evidence/）
gosec -severity medium -confidence medium -fmt json -out /tmp/gosec.json \
  -exclude-dir=docs-archive -exclude-dir=web ./...
go list -m all > /tmp/go-mod-all.txt
# govulncheck 需与 go.mod 匹配的工具链在 PATH 最前：
export PATH=/home/trae/.cache/go-mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64/bin:$PATH
govulncheck ./...            # No vulnerabilities found.
(cd web && pnpm audit --audit-level=low --json)
pnpm audit --audit-level=low --json   # 仓库根工具链
```

人工审查采用"入口路由/中间件 → handler → app 用例 → infra sink"的全链路追踪，对扫描器 taint 告警逐条回读上游校验，区分真实问题、已有缓解与误报；两个子代理分别完成越权/租户隔离与 SSRF/注入面的广度排查，其 High/Critical 候选均由主审回读代码复核后才写入本报告。

---

## 附：交付物

- 本报告（指定路径）：`/home/trae/iam-launch-20261223/04-security-review.md`
- 证据目录：`/home/trae/iam-launch-20261223/evidence/`（`gosec.json`、`govulncheck3.txt`、`go-mod-all.txt`、`pnpm-audit-all.json`、`pnpm-audit-prod.json`）
- 工作区副本：`/workspace/guliangiam-cru8yk7o/artifacts/04-security-review.md`
