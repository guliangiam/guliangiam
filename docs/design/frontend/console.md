---
doc_id: GL-IAM-DES-009
title: 管理控制台：路由、状态、API、权限、i18n 与交互测试
version: 1.2.1
status: draft
owner: 前端技术负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-DES-001
downstream:
- GL-IAM-DES-014
- GL-IAM-DES-015
- GL-IAM-DES-016
- GL-IAM-TST-001
related:
- docs/requirements/functional.md
- docs/requirements/non-functional.md
- docs/architecture/security-architecture.md
- docs/architecture/observability.md
- web/src/app/router/router.tsx
- web/src/features/navigation/menu.tsx
- web/src/shared/api/http.ts
- web/src/app/providers/AppProviders.tsx
- web/src/app/layout/ResourceGate.tsx
- web/src/shared/ui/PermissionGuard.tsx
- web/src/shared/i18n
- web/src/pages
- scripts/gen_frontend_registry.py
- scripts/check-frontend-coverage.py
- scripts/check-i18n-keys.py
- scripts/check-ui-wiring.py
- scripts/check-form-detail-patterns.py
- docs/adr/ADR-032-frontend-controller-view-separation.md
- docs/design/frontend/console.md
- docs/design/frontend/console.md
- contracts/registries/permissions.yaml
- contracts/registries/open-items.yaml
classification: internal
---

# 管理控制台

设计锚点：[DESIGN:frontend/console]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.2.1 | 2026-12-24 | 文档工程师 | 按 ENG-001 版本表秩序规则将当前版本行置于首数据行；仅规整版本记录，不改变控制台页面合同与菜单隐藏事实 | 待评审（07c 仅授权整改，非批准） |
| 1.0.2 | 2026-12-19 | 文档工程师 | front matter `downstream` 补 UX 设计文档引用（DES-014/015/016），闭合双向追溯；无正文语义变更 | 待评审 |
| 1.0.0 | 2026-12-13 | 前端技术负责人 | 建立控制台路由、菜单、会话与服务端状态、API 错误、权限、i18n、表单和测试设计 | 待评审 |
| 1.0.1 | 2026-12-19 | 架构负责人 | 移除未入库的过程证据引用，改为文字说明，不影响结论语义 | 待评审 |
| 1.1.0 | 2026-12-20 | 架构负责人 | 增加通知模板中心、渠道策略、投递台账与绑定验证的页面合同指针（DES-017） | 待评审 |
| 1.2.0 | 2026-12-22 | 文档工程师 | 按 ADR-046 增加 §12 P0 开箱体验与 P1 首批页面 IA、状态合同、权限和 C2 时序；不新增商业/AI 范围 | 待评审 |

## 1. 范围与需求映射

控制台覆盖公开登录、注册、邀请、找回密码、MFA/Passkey/QR/Face ID、授权同意、协议回调，以及认证后的 IAM、协议、基础设施、安全、AI、商业、治理、支持和系统页面。它是 API 的一种客户端，不是授权真源；菜单隐藏、按钮禁用和路由守卫都不能替代后端认证、CSRF、Casbin、ReBAC、scope、租户过滤和对象状态检查。

| 需求 | 设计承接 |
|---|---|
| FE-001/004/010/012/013 | 全业务域页面、路由/按钮权限、认证组件、可折叠导航和统一样式 |
| FE-002/005/007/008/009/011/012 | 主题、idle 提醒、主题编辑器、个人中心、系统信息、上传和导航 |
| FE-003 | 14 个语言目录、common/auth/resource/help 命名空间和回退 |
| FE-006 | 401 全局处理、并发去重、会话清理与重新登录 |
| FE-014～017 | CAS 登出、脱敏 transcript、支付二维码页和重置密码应用上下文 |
| ORG/USER/APP/COMM/AI/IGA/WLI 等域需求 | 对应列表、详情、创建/编辑、子资源、批量操作、审批和异常反馈；具体行为由各域设计约束 |

FE-001 的“覆盖所有后端域”以已发布后端业务域的可操作页面为范围。实验适配器、内部运维端点或未开放配置是否豁免需产品负责人书面裁决，不能仅靠导航白名单或“页面尚未迁移”自行缩减。

## 2. 前端结构与模块导航

技术基线为 React、React Router、TypeScript、Vite、Ant Design、TanStack Query、Zustand、i18next 和 Zod，依赖版本以 `web/package.json` 与锁文件为准，不在本文复制。页面位于 `web/src/pages/<域>/`，共享 API/UI/i18n 位于 `web/src/shared/`，会话、组织、主题和导航位于 `web/src/features/`，应用 shell、路由和 Provider 位于 `web/src/app/`。

ADR-032 的 Controller/View 分离以 `UsersPage.tsx`、`useUsersPageController.ts` 等为样例：Controller 组合查询、mutation、分页、筛选、权限和动作；View 负责布局与展示；纯转换、校验和 payload 构造放入可单测模块。不能宣称所有历史页面已完成同构迁移，但新增或重构页面应遵循该方向，避免在巨大组件中混合请求、状态、权限和 JSX。

| 路由组 | 主要页面模块 | 关键交互 |
|---|---|---|
| 公开认证 | `auth`、`mfa`、`device`、`account` 中的公开流程、邀请/注册、SAML/Social 回调、CAS 登出、同意页 | 登录方式选择、挑战、错误防枚举、品牌、应用上下文、密码过期和回跳 |
| Dashboard/身份 | `dashboard`、`organizations`、`org-domains`、`users`、`groups`、`invitations` | 组织树/策略/域名、用户子资源、组成员、邀请接受、导入导出 |
| 访问控制 | `applications`、`providers`、`roles`、`permissions`、`enforcers`、`resources`、`sessions`、`tokens`、`workload`、`rebac` | 客户端配置、密钥一次性展示、角色权限树、会话撤销、关系元组和工作负载 |
| 协议/目录 | `ldaps`、`syncers`、`radius-configs`、`radius-accountings`、`certs` | 目录预览/同步、RADIUS 配置与计费、证书和域名材料 |
| 基础设施/安全 | `webhooks`、`webhook-events`、`records`、`audit`、`entries`、`verifications`、`rules`、`captcha-providers`、`notification-providers`、`face-id-providers`、`keys`、`settings` | 投递追踪与重放、审计搜索/导出、风险/WAF、Provider 测试、密钥状态 |
| AI 与扩展 | `ai-gateway` 的 providers/models/aliases/routes/api-keys/quotas/prices/usage/health，以及 `models`、`agents`、`mcp-servers`、`actions` | 路由和限额、Key 一次性展示、用量筛选、健康、工具同步、Action 版本/日志 |
| 商业 | `products`、`orders`、`payments`、`plans`、`pricings`、`subscriptions`、`coupons`、`transactions`、`metering` | 商品购买、订单支付二维码、回调回执、退款、对账审批、订阅和计量事件/聚合 |
| 治理/支持 | `iga`、`risk`、`privacy`/IDV 入口、`tickets`、`forms`、`notifications`、`gateway` | 访问申请/审批、Campaign、JIT/PAM、风险决策、DSAR、工单、表单和网关站点 |
| 系统/个人 | `account`、`system-info`、`theme-editor`、`i18n`、`swagger`、`shortcuts`、`migration` | 个人资料/密码/MFA/Passkey/会话/同意、系统姿态、翻译、API 文档和受控迁移辅助；系统信息与迁移页不得暴露秘密、DSN 或任意 SQL 执行入口 |

页面目录存在不代表每个按钮已接通。路由覆盖、菜单可达、控件 wiring、帮助键、表单详情模式和真实写旅程是不同检查层，必须分别保留证据。

### 2.1 通知域的页面合同

`[代码事实]` 当前通知相关页面为 `web/src/pages/notifications/NotificationInboxPage.tsx`（个人收件箱，含“通知偏好”“渠道绑定”两个页签）、`NotificationListPage.tsx`（管理面投递台账）与 `web/src/pages/notification-providers/`（Provider 表单，含渠道专属字段）。`[目标设计]` 通知重构需要新增或扩展以下界面，详细交互与数据合同见 [DES-017](../infrastructure/notification.md)：

| 页面 | 角色 | 关键约束 |
|---|---|---|
| 模板中心 | 租户管理员 | 版本列表与状态机（草稿/审校/发布/下线）、变量 schema 编辑、按 locale 预览；发布需二次确认并展示差异 |
| 渠道策略 | 租户管理员 | 按事件键配置渠道顺序与必达补充；只允许在平台默认范围内收窄或重排，不得关闭平台强制必达项 |
| 投递台账与重放 | 运维/管理员 | 状态、尝试次数、Provider、错误分类筛选；重放必须填原因并二次确认；列表只显示掩码目标 |
| 绑定验证 | 最终用户 | 发起绑定→跳转渠道授权/回填校验码→展示验证结果；未验证绑定不得显示为可用 |
| 事件级订阅 | 最终用户 | 按事件与渠道的开关，必达类别置灰并给出原因说明 |

前端硬性要求：写操作必须可提交、可反馈、可刷新；掩码字段回写不得把掩码值当新密钥提交；错误码需映射到具体提示而非通用失败；新增文案必须进入 i18n 并保留帮助提示。

## 3. 路由、懒加载与菜单

`router.tsx` 聚合 auth、dashboard、identity、access-control、infra、security、ai、commerce、support 和 system 路由。公开认证路由不经过 AppShell；管理路由经过资源 i18n `ResourceGate`、懒加载壳、会话引导和错误边界。路由级代码分割按模块执行，加载/错误/403/404 有明确界面，避免空白页或无限 spinner。

菜单由静态九组定义、组织 `navItems/userNavItems` 和 `/auth/permissions` 派生的 `allowedMenus` 共同决定排序与可见性。三者合并时遵循：后端明确禁用或无权限的项不显示；组织自定义排序不能生成越权 URL；直接输入 URL 仍由路由守卫和后端授权处理。切换租户、权限变化或退出后必须清空旧菜单、路由 loader 数据和页面缓存，不能闪现上一租户内容。

路由、页面和菜单的生成投影由 `scripts/gen_frontend_registry.py` 维护，禁止手改生成文件。`check-frontend-coverage.py` 检查路由、懒加载目标、孤儿页面、菜单可达性、非导航白名单和生成菜单表闭合；白名单需要明确理由和责任人，不能为消除报错把真实未接通页面标成豁免。

## 4. 会话、租户与客户端状态

### 4.1 会话引导和 401

会话状态由数据库支撑的 HttpOnly Cookie 或受信 token 流程建立，Zustand 只保存必要的会话摘要、 impersonation token、主题、组织和导航 UI 状态。不要把 refresh token、客户端 secret、完整会话凭据或 Provider 密钥放入 localStorage。`localStorage` 中的会话标记只用于 UI，不具有认证权威。

```mermaid
sequenceDiagram
  participant U as 用户
  participant H as HTTP Client
  participant S as Session Store
  participant Q as QueryClient
  participant R as Router/AppShell

  U->>H: 发起管理 API 请求（Cookie/CSRF/Idempotency-Key）
  H-->>H: 401/强制改密/403/409/412/428/429 分类
  alt 401 且非认证页
    H->>H: 原子设置 redirect guard，并发 401 只处理一次
    H->>S: 清除 UI 会话与 impersonation 状态
    H->>R: 派发 auth:unauthorized，由 Router 保存 from 并跳登录
    H->>Q: 清理或标记需重新获取的私有查询
  else 强制改密
    H->>R: 并发去重并引导 /account 改密，保留原因
  else 权限不足/跨租户不可见
    H-->>U: 403/404 结果，不展示其他租户资源
  else 409/412/429/网络错误
    H-->>U: 字段错误、刷新冲突、Retry-After 或可重试提示
  end
```

401 处理由 `http.ts` 统一去重，认证页自身不重复跳转；登录成功后只回跳受信的站内路径，防止开放重定向。并发刷新令牌时应共享同一个刷新 Promise 或遵循后端契约，避免多个请求同时旋转导致 family 重用误判。修改密码、登出等豁免路径不能被强制改密守卫再次弹走。

### 4.2 可信租户切换

组织选择器只展示当前主体有权访问的组织。切换组织时：

1. 取消或失效旧组织相关的进行中查询，防止旧响应覆盖新租户。
2. 清除以旧 org 为 key 的列表、详情、统计、菜单和权限缓存，或确保 query key 完整包含可信组织。
3. 重新加载会话权限、导航、策略和首页；加载期间不展示旧租户数据。
4. 写操作使用当前可信上下文，不在 body 中伪造 `organizationId` 来提升权限。
5. 跨租户 scope 模拟/运维模式显示醒目的目标组织、票据/到期信息和退出入口；impersonation token 只保存在内存并随登出清理。

浏览器不能依赖隐藏组织 ID 作为安全边界；后端 `TrustedOrganizationID`、scope 和 RLS/显式谓词仍是最终裁决。

### 4.3 空闲超时与主题

FE-005 的 idle 提醒默认 30 分钟，组织可覆盖；前端倒计时只负责提示和引导续期/登出，实际 session idle/absolute 过期由后端判定。多标签页通过 storage 事件或 BroadcastChannel 同步活动与登出，避免一个标签已退出而另一个继续展示缓存数据。倒计时、系统休眠和时钟回拨不能让前端成为唯一过期依据。

主题支持 light/dark/system、组织品牌和主题编辑器。主题切换只改变展示变量，不能把高风险操作按钮、错误状态或焦点对比度降到不可辨识；自定义 CSS 需净化和限制作用域，已废弃的 CustomJs 不得恢复执行。

## 5. 服务端状态、API 合同与错误反馈

### 5.1 TanStack Query 约定

服务端列表、详情、权限、统计和 Provider 状态主要由 TanStack Query 管理。Query key 至少包含资源、可信组织、筛选、排序、分页和必要版本；详情包含资源 ID，子资源包含父资源 ID。切换租户、语言不改变业务数据缓存语义，但语言相关错误/字典可单独处理。

当前默认动态数据具有 staleTime/gcTime、保留上一页数据、4xx 不重试、5xx/网络错误最多两次等策略，具体值由缓存策略模块维护。写 mutation 默认不自动重试，避免重复非幂等副作用。页面在创建、更新、删除、绑定、审批、退款、同步和重放成功后，必须使相关列表、详情、统计和权限查询失效或用已验证响应精确更新；不能只关闭弹窗就显示成功。

`keepPreviousData` 在翻页和筛选时要配合请求序号/query key，避免旧页数据被误认为新筛选结果。分页必须使用服务端返回的 page/pageSize/total 或 cursor；当前页合计明确标为当前页，不能展示成全量总计。深分页、排序变化和 page 越界应回到合法页或显示空态，不循环请求。

浏览器中的服务端查询缓存默认保存在内存，不新增持久化令牌、完整会话凭据或个人目录。退出、401、切换租户和 impersonation 退出时清理相关查询与内存状态；语言、主题等非敏感偏好可按现有机制保留。导出文件、上传临时文件、下载的证据包和密码管理器缓存不属于 Query 清理范围，应通过短期下载 URL、浏览器下载管理和明确的用户提示控制，不在 localStorage、URL 或埋点中保留敏感副本。

### 5.2 HTTP、CSRF 与幂等键

`http.ts` 统一处理 Cookie credentials、CSRF Double Submit、Accept-Language、impersonation Authorization、结构化错误、Retry-After 和 JSON/FormData。CSRF cookie 名按生产 `__Host-csrf` 与开发 `csrf_token` 兼容读取；前端不能把 token 写入日志或 URL。

管理面 POST/PATCH 按 ADR-018 发送规范 UUIDv7/ULID `Idempotency-Key`，认证、OAuth、SAML、CAS、SCIM、Well-Known 等协议前缀不发送该管理门或至少不要求其响应重放。Key 在首次提交时生成，并在同一逻辑请求的网络重试、按钮重复点击和页面恢复中保持；收到明确最终响应后才结束。不同操作、不同请求体不能复用 key。

```mermaid
sequenceDiagram
  participant F as 表单/Controller
  participant H as HTTP Client
  participant A as API
  participant Q as Query Cache

  F->>F: Zod/字段校验 + 提交中锁 + 稳定 Idempotency-Key
  F->>H: POST/PATCH（CSRF、当前租户、revision）
  H->>A: 发送请求
  alt 成功且返回资源 ID/revision
    A-->>H: 200/201 + 资源或可查询结果
    H-->>F: 成功
    F->>Q: 失效列表/详情/权限/统计并等待必要刷新
    F-->>F: 关闭或进入详情，展示真实结果
  else 同键执行中 409 + Retry-After
    A-->>F: 提示处理中，按 Retry-After 查询/重试，不新建重复订单
  else 同键异体/并发 revision 409/412
    A-->>F: 保留输入，展示冲突并提供重新加载/合并
  else 428 缺键/429/5xx/网络未知
    A-->>F: 明确错误；未知结果先查询，不盲目换新 key 重提
  end
```

### 5.3 错误、冲突与部分失败

错误展示优先使用后端 `route.WriteError` 的稳定 code、消息、字段错误、request ID 和 Retry-After，通过统一 i18n 映射为用户可理解文案。OAuth/OIDC、SAML、SCIM、AI 数据面使用各自协议错误页面或解析器，不能把 HTML、纯文本或上游错误直接当 JSON 崩溃处理。

- 401：清理会话并引导登录；登录页错误不泄露账号是否存在。
- 403/404：显示无权限或资源不存在，不通过差异文案确认其他租户资源。
- 409/412：区分幂等冲突、状态冲突和 revision 冲突；保留用户输入，提供最新资源，禁止静默覆盖。
- 428：通常表示客户端漏发幂等键，应修复 API client，而不是让用户反复点击。
- 429：按 Retry-After 禁用重试并展示恢复时间。
- 422/400：字段错误定位到具体表单项，批量导入显示行号和逐项原因。
- 5xx/网络错误：保留可重试状态和 request ID；超时或连接断开不断言未执行，尤其支付、退款、审批、同步和用户创建。

批量操作必须返回逐项成功/失败。前端不能因部分成功显示“全部成功”，也不能在失败后把已选项全部清空导致重复操作；应保留失败项、提供结果导出或重试，并刷新真实状态。

## 6. 权限、按钮与高风险确认

`usePermissions` 和 `PermissionGuard` 支持 action/resource 级控制，加载中显示骨架而非先渲染敏感按钮。路由 `ResourceGate` 当前还承担 i18n 资源加载，不能把它误认为完整授权守卫；菜单过滤、路由权限和按钮 Guard 需要按路由声明一致配置。

高风险动作包括删除组织/应用/用户、修改角色权限、跨租户运维、模拟登录、MFA 重置、Passkey/凭证删除、密钥轮换、支付退款、对账审批、JIT/PAM 授权、域名和联邦 trust 变更。前端按风险展示确认、影响摘要、理由、票据或 step-up，不把 `Popconfirm` 当作完整审批。需要 AAL2/scope 的操作在后端尚未完全接通时，前端不能仅凭已有 MFA 页面宣称已完成保护。

密钥、Client Secret、Access Secret、AI Key、Provider secret 和恢复码采用“创建时展示一次 + 复制提醒 + 后续掩码/Set 状态”的组件。编辑时掩码保持原值表示不修改，不得把掩码字符串作为新 secret 提交。复制、下载和展示不写分析埋点或 console；敏感 transcript 只渲染服务端脱敏后的内容。

## 7. i18n、帮助、品牌与格式化

i18n 有 14 个语言目录和 common/auth/resource/help 命名空间。zh-CN、zh-TW、en 维护真实语义，其余语言可由生成器回退英语；键树一致不代表全部人工翻译。新增文案至少维护三种源语言的真实语义，其他语言按生成流程处理并记录未翻译覆盖，不得用相同占位文本冒充本地化。

`FieldHelpInjector` 和 `web/src/shared/i18n/help/descriptions.json` 为字段提供说明。帮助内容区分合法格式示例与 TODO/TBD、待补充、无意义复述；设计器中的“占位字段”若是真实功能不得误删。帮助源经 `gen-help-locales.py` 生成，`check-i18n-keys.py` 检查键引用，生成文件不手改。

日期、时区、数字、金额、币种和手机号按用户/组织 locale 格式化，但不改变 API 传输格式。金额计算和校验使用十进制字符串/整数最小单位，禁止 JS 浮点累计后直接提交；币种决定小数位，服务端仍重新计算。错误码、状态、枚举和路由权限的显示映射应有 fallback，未知值不能导致整页崩溃。

登录页和组织主题使用已验证的品牌配置；自定义 URL、CSS 和 logo 地址需防止 `javascript:`、危险 data URL、开放重定向和跨租户资源混用。语言切换后重新加载必要资源包、错误文案和时间格式，不重置当前筛选到错误租户。

## 8. 表单、列表与复杂工作台

### 8.1 表单和详情

创建/编辑表单使用统一 ResourceFormPage 或同族页面模式，按语义宽度类布局，复用组织、用户、应用、Provider、Scope、模型等选择器。选择器必须处理远程搜索、分页、禁用项、已删除回显和跨租户 ID；不能只加载第一页导致已有值显示为原始 UUID。

提交前进行必填、长度、URL、JSON、金额和条件字段校验；服务端字段错误回填并保留输入。编辑页加载详情后保存 revision，提交时携带当前并发控制所需版本；成功后更新 revision。Tabs、Collapse 和弹窗中的子资源各自处理加载、空态、失败和未保存变更，不能因某个 tab 未挂载就提交缺失字段或把未加载集合当作空集合整体替换。

应用、组织、用户、Provider 和支付等复杂详情按区块拆分。整体替换 roles/groups/identities/providers/MFA 时，只在用户明确保存该集合时提交完整差异，避免其他 tab 的旧状态覆盖。删除预检展示真实关联摘要，阻断项与可级联项分开。

### 8.2 列表、筛选与批量

列表包含稳定分页、排序、筛选、刷新、加载/空/错误状态和批量选择。筛选条件进入 URL 或可恢复的 controller 状态，刷新页面后不丢失有效上下文；切换租户必须清空组织相关选项和选择。导出沿用当前筛选和授权，不能只导出当前页却命名为全部。

批量导入提供模板、文件要求、上传进度、逐行结果和失败原因；大文件采用后端任务时展示任务状态而非伪造完成。危险批量操作显示选中数量和影响范围，跨页选择必须明确“当前页/全部符合条件”，避免误选。

### 8.3 专用工作台

- 商业：订单支付状态以后端确认和查询为准，二维码页展示金额、币种、订单、过期和支付结果；轮询在页面隐藏/卸载时停止，重复回调不触发重复下单。退款显示可退余额和处理中/未知状态。
- AI：Provider 测试、模型路由、配额、价格和用量使用不同表单；Key 只展示一次，流式请求调试不得把上游密钥或敏感提示词写入日志。
- IGA/Risk/Workload：申请、审批、生命周期和信任配置显示时间窗、状态、冲突和回收结果；服务账号密钥与用户模拟明确区分。
- 审计/Transcript：筛选条件、时间范围、脱敏和导出审计清晰；不得在浏览器端尝试还原被脱敏字段。
- 公开认证：登录、MFA、QR、Face ID、Passkey、邀请和重置需适配移动端、弱网、键盘和密码管理器，错误不能泄露账号或组织存在性。

## 9. 可访问性、响应式与性能

关键旅程覆盖 390、768、1024、1440、1920 等视口。表格在窄屏使用明确的横向滚动或卡片化详情，不把操作按钮挤出可视区；Drawer/Modal 有焦点陷阱、Esc 关闭、标题和返回焦点，危险操作不依赖颜色 alone。表单 label、错误关联、必填提示和按钮可访问名称完整，图标按钮有翻译后的 aria-label。

色彩对比度、键盘 Tab 顺序、焦点可见性、屏幕阅读器状态播报和 `prefers-reduced-motion` 纳入登录、表单、审批、支付和导航测试。图表提供数据表或可读摘要，颜色不是区分成功/失败的唯一方式。

性能方面使用路由懒加载、重型编辑器/图表按需加载、查询去重、合理 staleTime、虚拟或分页长列表和 bundle 预算。首屏预算由 `scripts/check-bundle-budget.py` 与当前基线维护，不在本文写死数值。前端性能指标通过 Sentry/Web Vitals 采集时去除 URL 中的 token、code、email 和敏感 query；采样和上报不得包含表单值。

## 10. 测试策略与质量门禁

| 层级 | 覆盖重点 | 主要工具/入口 |
|---|---|---|
| 纯函数/组件单测 | payload、校验、金额、权限、错误映射、i18n、Controller、表单和状态 | Vitest、Testing Library；`pnpm --dir web test --run` |
| 路由/页面静态闭合 | 路由与页面、懒加载、菜单、孤儿页、权限 Guard、wiring、帮助键和表单模式 | `check-frontend-coverage.py`、`gen_frontend_registry.py --check`、`check-ui-wiring.py`、`check-form-detail-patterns.py --strict` 等 |
| 契约检查 | Schema 生成类型、OpenAPI client、权限/路由注册和禁止手改生成物 | Schema/OpenAPI/注册表门禁与 `typecheck` |
| 浏览器 E2E | 登录/MFA、租户切换、CRUD、冲突、幂等、支付、审批、治理和移动端关键旅程 | Playwright，`ENABLE_E2E=true` 与隔离后端/数据库/测试口令 |
| 可访问性/视觉 | 键盘、焦点、对比度、明暗主题、响应式和错误/空/加载态 | Playwright/Testing Library 及经批准的人工检查 |
| 构建与质量 | typecheck、lint、format、test、build 和首屏预算 | `pnpm --dir web typecheck/lint/format:check/build` 与 CI |

测试不能只查询“按钮存在”。写旅程至少执行：填写合法数据、提交、观察 loading 和防重复、核对请求体/Idempotency-Key、模拟失败或冲突、看到反馈、刷新列表/详情并验证后端状态。权限测试同时覆盖无权限隐藏、直接 URL、API 403 和跨租户切换；错误测试覆盖 401 并发、403/404、409/412、428、429、5xx、超时和部分失败。

Playwright 配置的开发端口、webServer、projects 和 fixture 以 `web/playwright.config.ts` 为准；当前 Vite 开发端口为 7101。Cypress 仅有少量历史规格且配置仍使用旧端口 7001，不应把它当作与 Playwright 等价的主 E2E 门禁。历史 Vitest/Playwright 通过数量只属于对应日期和工作树，本轮未复跑，不能作为当前全绿证明。

## 11. 可观测性、发布与已知边界

前端日志和错误上报携带路由、request ID、状态码和稳定错误码，不携带密码、OTP、完整 token、 secret、支付信息或个人资料。离线 banner、请求失败、慢查询和 Web Vitals 用于发现体验问题；前端指标不能替代后端认证、审计和 SLO。发布时静态资源、缓存策略、语言包和生成类型需与后端版本兼容，旧页面在滚动发布期间遇到新错误码应有通用降级。

已知边界必须在对应计划中保留：`[待确认]` OPEN-FE-09 的统一通知中心边界、FE-10 的 signinUrl/promptUrl/logoutRedirectUrl 运行时生效、FE-11 的应用级品牌色 Schema/公开投影/主题优先级，以及 OPEN-API-103 的前端 412 全实体处理。i18n 键齐全不等于人工翻译完整，路由/菜单静态闭合不等于全部按钮已完成真实后端 E2E，历史覆盖率数字也不等于当前语句/分支覆盖率。

本轮只编写设计文档，未执行 typecheck、lint、Vitest、Playwright、构建或浏览器检查。验收报告需记录代码基线、工作树改动、Node/pnpm 版本、后端与数据库版本、浏览器/视口、是否隔离环境、执行命令、退出码和失败用例；未执行的外部支付、短信、Passkey 设备和真实 IdP 旅程继续标记为待验证。

## 12. P0/P1 首批页面与交互增量（2026-12-22）

### 12.1 P0 开箱体验

| 切片 | 页面/组件落点 | 必备状态与交互 | 验收 |
|---|---|---|---|
| 演示数据与横幅 | 本地/compose demo 环境横幅、初始化或空态中的“载入演示数据”入口、重置确认弹窗 | 仅 demo profile/非生产可见；展示库名脱敏摘要、加载进度、真实场景生成结果；重置必须二次确认并说明只影响本地演示卷；`DEMO_MODE` 不承担授权 | AC-PDX-001/002 |
| 管理员 Tour | 复用 `web/src/shared/ui/GuidedTour/GuidedTour.tsx`，顶栏帮助菜单提供“重新播放引导” | 6 步深链到真实路由；路由不存在、权限不足、目标未渲染时可跳过并记录；完成态以真实数据/接口判定；localStorage 键 `guliangiam-tour-completed` 仅记录本设备提示 | AC-PDX-003 |
| StateView/错误文案 | 新增/组装 `StateView/`、`EmptyState`，复用 `ErrorAlert`、`QueryErrorResult`、Loading 与 `GlobalErrorBoundary` | 加载、空、无权限、404、409/412、429、5xx、超时、部分失败；保留 code、requestId/traceId、重试/返回；文案来自错误注册表/i18n，不手抄码值 | AC-PDX-004 |
| Provider 测试连接 | Provider 列表行、详情抽屉、创建/编辑表单底部测试面板 | 已保存测试走 `{id}` 端点；未保存测试走集合级端点；七类结果、仅结构校验警告、临时 secret 不持久化、SSRF/超时/限流提示、审计反馈 | AC-PDX-005/006，详见 DES-016 §14 |
| 通知可靠性与渠道 | 通知中心的渠道、模板、策略、投递台账和死信重放页；新增 Webhook/Slack/Teams 类型 | 展示 worker/attempt/死信/重放状态但不提供伪造“成功”；管理面通知渠道与用户个人 IM 绑定入口分组隔离；C2 前不展示未注册枚举 | AC-PDX-007…009，详见 DES-017 §22 |

### 12.2 P1 首批 IA

1. **账号与会话（B1/P1-A）**：账户中心安全区和管理员用户详情共享会话投影；提供单会话撤销、撤销其他会话、批量踢出、当前会话/最后管理员保护、token 延迟提示和审计跳转。注册项规则由服务端配置驱动，前端不新增拖拽编辑器；字段策略矩阵在 C2 后提供最小表单。
2. **入驻与访问策略（B2/P1-B）**：邀请码列表/创建抽屉展示 email/code/pattern、次数、有效期、应用和核销记录；访问控制盘点页只读聚合 CIDR、可信代理 XFF 跳数、会话/IP 限制、break-glass 与独占登录，每条给出阻断原因、权威配置深链和审计链接；组织策略中心采用只读分组卡片，不做全局大表单。
3. **审计与安全运营（B6/P1-C）**：审计详情提供双栏取证时间线、request/trace 过滤、脱敏标记和导出；安全态势看板只做低基数只读聚合、时间范围、降级态和深链，不提供绕过审计的操作。
4. **JIT 与备份（B4/B8）**：JIT 页面在安全评审和 C2 后实现申请、两级审批、状态机、到期/回收时间线；本批仅固化 ADR-025 规格，不增加可点击假流程。备份恢复入口链接 OPS-003 的演练记录和 runbook，未取得隔离演练证据前显示“目标流程/未演练”。

### 12.3 共同前端约束

所有新页面必须遵守 Controller/View 分离、权限点登记、i18n/help 生成、空态/错误态、表单宽度和确认弹窗门禁；不得为演示数据、JIT、备份恢复或通知渠道创建只在前端返回成功的 mock 写操作。新增路由、权限、错误码、审计事件、env 或 OpenAPI 字段必须随实现 PR 更新注册表与生成物；本设计批次不手改前端契约类型，也不把支付、商业化、AI/LLM 或 NCI 纳入这些页面范围。
