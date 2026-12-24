---
doc_id: GL-IAM-DES-011
title: 全链路重构设计方案
version: 1.0.6
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-DES-010
- GL-IAM-DES-001
- GL-IAM-ARC-002
- GL-IAM-ARC-005
downstream:
- GL-IAM-DES-012
- GL-IAM-DES-013
- GL-IAM-DES-014
- GL-IAM-DES-015
- GL-IAM-DES-016
- GL-IAM-TST-001
related:
- docs/design/refactor/static-baseline.md
- docs/design/refactor/roadmap.md
- docs/design/iam/core.md
- docs/design/frontend/console.md
- docs/database/persistence-portability.md
- docs/architecture/security-architecture.md
- docs/GuliangIAM-开发规范.md
- contracts/registries/provider-kinds.yaml
- contracts/registries/errors.yaml
- contracts/schema/20_identity.yaml
- internal/app/providers/unified_registry.go
- internal/platform/pagination/pagination.go
- internal/infra/dialect/dialect.go
- web/src/pages/providers/ProviderDetailPage.tsx
- web/src/shared/ui/ResourceFormPage.tsx
classification: internal
---

# 全链路重构设计方案

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.6 | 2026-12-24 | 文档工程师 | 按 J-05 标注 `80c7d3f` 属于上游 `casdoor/casdoor` 浅克隆、非本仓可解析提交；该引用用于外部对标，不冒充本仓历史 | 待评审（07c 仅授权整改，非批准） |
| 1.0.5 | 2026-12-19 | 文档工程师 | 字段能力注册表 `provider-fields.yaml` 已由 `a4b78f1` 落地，清除失效的（待建）标记 | 待评审 |
| 1.0.4 | 2026-12-19 | 文档工程师 | front matter `downstream` 补 UX 设计文档引用（DES-014/015/016），闭合双向追溯；无正文语义变更 | 待评审 |
| 1.0.3 | 2026-12-19 | 文档工程师 | front matter 补反向 upstream/downstream 引用，闭合 B1 双向闭包；无正文语义变更（DES-013 批次 B1） | 待评审 |
| 1.0.0 | 2026-12-19 | 架构负责人 | 基于静态基线给出目标架构、持久层、迁移、异常、类型安全、Provider 统一入口、资料同步、登录注册视觉、安全审计与文档体系方案 | 待评审 |
| 1.0.1 | 2026-12-19 | 架构负责人 | 补充 Casdoor（80c7d3f）对标事实：可借鉴的产品结构与明确不借鉴的实现反模式 | 待评审 |
| 1.0.2 | 2026-12-19 | 文档工程师 | 修正第 10 节文档数量口径：区分 Markdown 文件、受控文档、ADR 与生成物并注明统计时点 | 待评审 |

设计锚点：[DESIGN:refactor/blueprint]

## 1. 目标架构与模块边界

### 1.1 保持不变的部分

重构不改变既有架构承诺：模块化单体、Clean Architecture 四层单向依赖、PostgreSQL 为唯一升级基线、无 ORM、声明式 Schema 生成 DDL、OpenAPI 由路由声明生成。这些是 ADR-001、ADR-002、ADR-006、ADR-012、ADR-022 的既有决策，不属本次可变更范围。

同理，`domain → app → infra → transport` 的依赖方向、`platform` 横切定位、`bootstrap` 组合根职责、IAM/AI/Commerce 三上下文边界（ADR-039）全部保留。本次重构是“在既有骨架内收敛横切能力”，不是重新分层。

### 1.2 需要新增的横切层

现状的重复与不一致集中在“每个模块各自实现同类横切逻辑”，因此目标架构新增四个受门禁约束的横切构件，其他模块只允许使用、不允许绕开。

| 构件 | 落位 | 职责 | 现状问题 |
|---|---|---|---|
| 查询构造器 | `internal/infra/postgres/querykit`（新增） | 生成 SELECT/COUNT/ORDER/LIMIT 片段，标识符白名单取自 Schema | 各仓储手写 WHERE 与 count SQL，谓词两处维护 |
| 字段能力描述 | `contracts/registries/provider-fields.yaml`（新增） | 声明每类 Provider 的字段分组、必填、密级、校验 | 三套前端字段与三套后端校验 |
| 资料字段策略 | `internal/domain/users/profile_policy.go`（待建）（新增） | 以字段为单位的可写性策略（自助/管理面） | 两条写路径各自校验 |
| 品牌投影 | `web/src/shared/lib/branding.ts`（待建）（新增） | 把应用 UI 配置解析为唯一品牌描述符与主题令牌 | 登录、注册、定制页各自解析 |

新增构件必须是“薄”的：不引入框架、不改变领域模型、不新增运行时依赖。任何构件若需要超过 300 行核心逻辑，应重新评估是否可直接复用现有 `pagination`、`dialect`、`errors` 包。

### 1.3 边界规则（新增门禁口径）

1. `internal/infra/**` 之外禁止出现 SQL 字面量（沿用现有 Rule 10 基线 0，`check-layers.sh`）。
2. 仓储内的 SQL 标识符拼接只允许出现在 `querykit`；其他包出现 `fmt.Sprintf` 拼接 SQL 一律判失败。
3. Provider 的子类型差异只允许表达在注册表与适配器中，`transport` 层不得出现按 kind 分支的字段校验。
4. 前端页面不得直接解析应用 UI 配置 JSON，必须经品牌投影。

## 2. 持久层统一抽象

### 2.1 现状事实

`internal/platform/pagination/pagination.go` 已统一 `ClampPageSize`、`ClampPage`、`Offset` 三个语义；`internal/infra/dialect` 已抽象 `Limit(offset, limit)` 的方言差异；`internal/domain/uow` 已抽象事务访问器。缺口在“查询谓词与列清单的构造”：`internal/infra/postgres/users/repository_list.go` 等仓储把过滤条件分别拼进 list SQL 与 count SQL，`internal/infra/syncer/database_syncer.go` 是少数需要动态表名/列名的位置，靠 `isValidIdentifier` 白名单兜底。

### 2.2 目标抽象

```
internal/infra/postgres/querykit
├── query.go      // Query：Select/From/Where/Args/Order/Limit 的唯一装配点
├── filter.go     // Filter：列白名单 + 操作符枚举 + 参数占位符
├── order.go      // Order：列白名单 + 方向枚举，未知列拒绝而不是静默忽略
├── page.go       // 复用 platform/pagination，输出 LIMIT/OFFSET 片段
└── batch.go      // BulkInsert：分块多行 VALUES，块大小 500
```

关键接口（示意，落地时以代码为准）：

```go
type ListSpec struct {
	Table   Table                 // 来自 Schema 生成的白名单
	Columns []Column              // 显式列，禁止 SELECT *
	Filter  Filter                // 列白名单 + 操作符
	Order   Order                 // 列白名单 + 方向
	Page    pagination.Params
}

type Result[T any] struct {
	Items []T
	Total int
}

func List[T any](ctx context.Context, q Querier, spec ListSpec, scan func(rows pgx.Rows) (T, error)) (Result[T], error)
```

设计要点：

1. **谓词单一来源**：`Filter` 编译一次，同时用于 `SELECT` 与 `COUNT(*)`，从结构上消除两处不一致。
2. **标识符白名单**：`Table`/`Column` 由 Schema 生成器产出（与 `db/postgresql` 同源），非白名单列在编译期无法表达；`syncer` 这类必须动态的场景改为调用 `querykit.Ident(name)`，其内部保留现有正则校验。
3. **参数化唯一路径**：值一律走占位符参数，`querykit` 不提供值插值 API。
4. **批量**：`BulkInsert` 统一分块与冲突策略（`ON CONFLICT DO NOTHING`/`DO UPDATE` 由枚举指定），用于审计、Outbox、计量等高写入表。
5. **可选游标**：对 `audit_events`、`metering_*` 这类高偏移表提供 `Order+Cursor` 变体，避免深翻页。
6. **方言**：`querykit` 只产出 PostgreSQL 片段，MySQL 仓储走 `dialect` 的等价实现，不共享字符串。

### 2.3 索引、外键与完整性

结构完整性继续以声明层为准（258 个索引、267 个外键、123 个 CHECK）。本次补充三条治理规则：外键列必须有支撑索引（现有 `scripts/check-fk-coverage.py` 扩为强制）；高频列表过滤列必须有覆盖索引（以 `idx_providers_org_category` 为范式）；唯一约束必须先证明业务唯一性，禁止用唯一索引替代业务校验。

### 2.4 验收标准

| 判据 | 目标 |
|---|---|
| 仓储内 `fmt.Sprintf` SQL | 0（`querykit` 与 `syncer` 白名单除外，并列入允许清单） |
| list 与 count 谓词一致性 | 100% 由同一 `Filter` 编译，新增单测覆盖 |
| 列表端点分页语义 | 全部走 `pagination` + `querykit`，偏差须登记例外 |
| 批量写入 | 审计/Outbox/计量三处使用 `BulkInsert` |
| 门禁 | `check-sql-columns.py`、`check-sql-portability.sh`、`check-fk-coverage.py` 全绿 |

## 3. 版本化迁移策略

现状已具备声明式生成、配对回滚与校验和账本（`guliangiam.schema_migrations`），本次不重造，只补三类缺口。

1. **扩展-收缩三段式**：破坏性列变更禁止单版本完成。步骤固定为“新增可空列/新表 → 双写并回填 → 切换读 → 删除旧列”，每段独立版本、独立回滚，任何一段失败都能停在可用状态。
2. **结构迁移内 DML 归零**：`V31`、`V32` 是用户单独批准的窄例外，声明在 Schema YAML 中并由 `check-migrations.sh` 逐语句限定。后续回填一律走显式数据迁移裁决，不新增结构内 DML。
3. **迁移可预演**：新增 `cmd/migrate plan`（只输出待应用版本、影响对象、预估锁级别）与 `cmd/migrate verify`（对账本与文件校验和），使发布前能回答“这一步会锁哪张表”。

回滚策略保持“配对 down 脚本 + 应用版本可回退 + 数据不回滚”的既有原则：结构可回退，业务数据以备份恢复为准，禁止在 down 脚本里写数据删除。

验收判据：迁移重放两次幂等；`check-migrations.sh` 零违规；每个版本 `execution_ms` 与锁级别有记录；破坏性变更在评审单中必须附三段式分解。

## 4. 统一异常与错误码

现状已统一到 `internal/platform/errors` 与 `route.WriteError` 系列，问题是“错误码集合靠人工同步”。目标方案：

1. **单一错误码表**：`contracts/registries/errors.yaml` 作为唯一来源，生成 Go 常量（`internal/platform/errors/codes_gen.go`（待建））与前端类型（`web/src/shared/api/error-codes.ts`（待建）），两侧都禁止手写字符串。
2. **协议面隔离**：管理面/认证面走 `route.WriteError`，OAuth 走 `WriteOAuthError`/`WriteProtocolError`/`WriteResourceError`，SCIM 走 `WriteSCIMError`，映射表按 surface 分开，禁止跨面复用响应契约。
3. **异常分类**：`InvalidArgument`、`Unauthenticated`、`PermissionDenied`、`NotFound`、`Conflict`、`FailedPrecondition`、`RateLimited`、`Unavailable`、`Internal` 九类与 HTTP 状态一一对应，新增错误码必须声明所属类与可重试性。
4. **前端呈现**：`useMutationError` 按 status 与 code 分发；所有错误必须落到用户可读文案（i18n key），未登记 code 走兜底文案并记日志，禁止把后端 `detail` 直出。

验收判据：Go 侧无字面量错误码；前端无未登记 code；`check-errors.py` 与新增的 `check-error-codes-sync.py` 全绿；异常路径单测覆盖每类至少一例。

## 5. 类型安全（消除 any 与隐式转换）

### 5.1 前端

现状基础良好：`strict: true`，`typescript/no-explicit-any` 已设为 error，`web/src` 中 `any` 仅 1 处，`as any` 1 处，`@ts-ignore` 0 处。剩余风险在索引访问与可选属性，以及少数 `as unknown as` 断言。

目标：分两步开启 `noUncheckedIndexedAccess` 与 `exactOptionalPropertyTypes`，先修 `shared/api` 与 `shared/ui`，再扩到 `pages`；禁止 `as unknown as`（用 oxlint `no-restricted-syntax` 拦截），确需断言处必须附带原因注释与单测。响应类型继续以 zod schema 为源（`web/src/shared/api/iam/user.ts` 已用 `z.infer`），表单值类型由 schema 推导，不再手写平行接口。

### 5.2 后端

`any` 出现 7,287 次、`map[string]any` 3,336 处，绝大多数集中在元数据、JSON 列、第三方响应解析。目标不是清零，而是**建立允许清单与收紧边界**：

1. 新增 `contracts/registries/type-safety.yaml`，按包登记允许的动态类型用途与数量上限。
2. 领域层禁止 `map[string]any` 承载业务字段，必须定义结构体；JSON 列改为 `json.RawMessage` + 显式解码函数。
3. transport 层 DTO 禁止 `any` 字段，未知字段用 `json.RawMessage` 透传并显式校验。
4. 以 `go vet` + 自定义静态检查统计越界数量，超基线即失败。

验收判据：领域层 `map[string]any` 为 0；transport 层 `any` 为 0；允许清单与实测一致；前端 `any` 与 `as any` 均为 0 且两项 TS 严格开关开启。

## 6. Provider 统一新建入口与差异化参数框架

### 6.1 现状

后端已有统一服务 `internal/app/providers/`（`UnifiedService`、`unified_registry.go`、`delegated.go`）与统一路由 `/api/v1/providers`；`contracts/registries/provider-kinds.yaml` 用 `managed_via` 声明哪些 kind 由专用子系统托管（`ldap`、`captcha_*`、`faceid`、`aliyun_face_body`）。但这仍意味着三张专用表（`captcha_providers`、`face_id_providers`、`notification_providers`）与三套 CRUD 路由并存：`/api/v1/captcha-providers`、`/api/v1/face-id-providers`、`/api/v1/notification-providers`。前端已经把这些新建入口重定向到 `/providers/new?category=...`（`web/src/app/router/security-routes.tsx`、`provider-create-redirect.test.tsx`），但详情页仍是三个独立组件（`CaptchaProviderDetailPage`、`FaceIdProviderDetailPage`、`NotificationProviderDetailPage`），各自维护 patch payload 与字段组件。

结论：入口层已统一，**写入路径与字段定义未统一**，这才是本项要解决的核心。

### 6.2 目标设计

1. **单一写入路径**：所有 Provider 创建/更新都经 `UnifiedService`，专用端点改为“兼容外壳”——保留路径与权限键，内部委托统一服务，不再各自实现校验与持久化。
2. **字段能力注册表**：新增 `contracts/registries/provider-fields.yaml`，按 kind 声明字段组（连接、凭据、路由、策略）、必填、密级、校验器与 UI 控件类型。后端据此生成校验，前端据此渲染，两侧不可能再漂移。
3. **适配器端口**：为 `captcha`、`faceid`、`notification` 三类定义 `NativeStore` 端口（创建/读取/更新/删除 + 连接测试），由 `internal/infra/postgres` 实现，统一服务通过端口写入专用表；现有 `createNativeDetail` 分支收敛为端口调用。
4. **单一面向前端的详情契约**：`GET /api/v1/providers/{id}` 返回 `family/kind/variant` 与按注册表裁剪后的字段集合，专用详情页只保留“类型特有面板”，公共壳、权限、审计、测试连接按钮复用统一组件。
5. **权限键收敛**：三类专用权限键并入 `providers:*` 体系，旧键保留为别名并在 OpenAPI 标记 deprecated，避免一次性破坏现有策略。

### 6.3 分步落地

第一步（不改行为）：新增字段注册表与生成器，前端改为注册表驱动渲染，保持现有端点。第二步：专用端点内部委托统一服务，双写校验并行对比，差异记日志。第三步：删除重复校验与重复持久化代码，专用端点仅做字段裁剪。第四步：清理前端三个详情页的重复 payload 逻辑。

### 6.4 验收标准

| 判据 | 目标 |
|---|---|
| 创建入口 | 仅 `/providers/new` 一个，旧路径全部重定向且无独立表单逻辑 |
| 写入实现 | 三类专用表的写入只经 `UnifiedService` + `NativeStore` |
| 字段定义 | 前端与实际校验 100% 来自 `provider-fields.yaml` |
| 权限键 | 单一族 `providers:*`，旧键 deprecated 且有兼容测试 |
| 测试 | 四类 Provider（身份/验证码/人脸/通知）各覆盖创建、编辑、测试连接、删除成功与失败路径 |

## 7. `/account` 与用户管理详情的数据同步

### 7.1 现状差异

自助资料页走 `GET/PATCH /api/v1/auth/profile`（`internal/transport/http/api/v1/users/chi_selfservice.go`），管理面走 `GET /api/v1/users/{id}` 与 `PUT /api/v1/users/{id}/profile`（`internal/transport/http/api/v1/users/routes.go`）。三条事实导致不一致：更新语义不同（PATCH 部分合并 vs PUT 整体替换）；可写字段集合不同；前端两个页面各自维护字段映射与校验，`AccountPage` 与 `UserDetailPage` 无共享表单。

### 7.2 目标设计

1. **单一领域策略**：新增 `profile_policy.go`，以字段为单位声明 `self` 与 `admin` 两种可写性（如 `displayName` 两者可写，`email` 自助需验证，`status` 仅管理面），两条用例都调用同一 `ApplyProfilePatch(policy, patch)`。
2. **统一写入语义**：内部统一为“字段级补丁”，对外保留 PATCH（自助）与 PUT（管理面）两种 HTTP 语义，但 PUT 在服务端展开为全字段补丁，避免两套合并逻辑。
3. **共享审计**：两条路径写同一审计事件类型，`actor_kind` 区分 `self`/`admin`，字段级差异入审计明细，凭据字段永不入审计。
4. **前端复用**：抽出 `ProfileFormFields`（`web/src/shared/ui`）承载字段渲染与校验，`AccountPage` 与 `UserDetailPage` 共用；zod schema 单份；保存后统一失效 `user` 与 `profile` 两个 query key，保证两页切换数据一致。
5. **一致性校验**：新增契约测试，对同一组共享字段分别走自助与管理面路径，断言落库结果与审计事件一致。

### 7.3 验收标准

字段可写性矩阵成文并进注册表；两条路径共享校验与写入实现；共享字段落库结果一致；两页共用表单组件且无重复映射；审计事件可区分 actor 且无敏感字段。

## 8. 登录、注册与应用界面定制的视觉交互

### 8.1 现状

`LoginPage`、`SignupPage` 共用 `LoginShellLayout`，后者直接消费应用配置字段（`formCss`、`customCss`、`headerHtml`、`footerHtml`、`formBackgroundUrlMobile`、`formOffset` 等）；定制页 `web/src/pages/applications/tabs/UiCustomizationTab.tsx` 编辑同一批字段并做预览。问题在于三处各自解析、各自拼接，样式与交互状态（错误、加载、禁用、移动端断点）没有统一规范。

### 8.2 目标设计

1. **品牌投影单点**：`branding.ts` 把应用 UI 配置解析为 `Branding` 描述符（logo、主色、背景、页眉页脚、CSS 块、登录项顺序、移动端覆盖），登录/注册/定制预览三个消费点只接受该描述符。
2. **主题令牌单点**：由 `Branding` 生成 Ant Design `ConfigProvider` token 与 CSS 变量，禁止页面内写死颜色与像素；现有硬编码值逐步迁移到令牌。
3. **交互规范**：统一表单宽度与间距节奏；统一提交态（loading、禁用、二次点击保护、重复提交幂等键）；统一错误展示（字段级 + 表单级 + 可重试）；补键盘可用性（Enter 提交、Tab 顺序、可见焦点环）与 caps-lock 提示；移动端断点统一为 768/1024。
4. **预览即真实**：定制页预览复用登录页渲染组件，而不是另写一套预览 DOM，消除“预览与线上不一致”。
5. **参考 Casdoor 的范围限定**：借鉴其“应用级品牌配置 + 登录项可编排 + 内置预览”的产品结构，不引入其配置字段命名、不复制其前端框架，字段仍以本项目 `applications` 表与 `app_form_config` 为准。

### 8.3 验收标准

三个消费点使用同一 `Branding` 描述符；页面内无新增硬编码色值；登录/注册在 1440 与 390 两个视口下视觉回归通过；a11y 用例（标签、焦点、错误朗读）通过；定制页预览与登录实渲染为同一组件。

## 9. 四大安全审计基线

四份子报告必须各自独立结论，不允许合并成一份“总体安全良好”。基线如下，证据级别按 L1–L6 标注。

| 维度 | 检查对象 | 主要证据 | 通过判据 |
|---|---|---|---|
| 代码安全 | 编码规范、依赖风险、注入、入参边界 | gosec、`pnpm audit`、`check-api-params.py`、`querykit` 白名单、动态 SQL 允许清单 | 高危 0、中危 0 或全部有处置记录；入参边界在 transport 层全覆盖 |
| 信息安全 | 敏感信息存储与传输、细粒度权限、认证与会话 | 凭据脱敏门禁、TLS 配置、`scopeauthorizer`、会话状态机、令牌绑定 | 无明文凭据落库；越权路径全部拒绝；会话撤销可验证 |
| 功能安全 | 异常处理、降级、故障恢复、边界兼容 | 错误码覆盖、超时/重试/熔断、Outbox 重放、迁移回滚 | 每类异常有确定响应；降级有开关与告警；故障恢复有演练记录 |
| 数据安全 | 采集、存储、传输、销毁、合规 | 字段密级、加密存储、保留策略、DSAR 流程、备份加密 | 每个 PII 字段有密级与保留期；删除请求链路可执行可审计 |

审计方法统一为“清单驱动 + 抽样取证 + 复现脚本”：每项结论必须能指向具体文件、路由或表，并附可重跑命令；无法取得 L6 的项写“未验证”，不写“通过”。

## 10. 七阶段文档体系与模板要素

文档体系已存在（`docs/README.md` 为导航；统计时点 `c2bd02f`：132 个 Markdown 文件，其中 58 份受控文档、40 篇 ADR、33 份生成物），本次不重建，只做三件事：

1. **闭合证据链**：把 `.trae/documents/sdlc-evidence/*` 中被 37 份文档引用的证据迁入仓库受控目录（建议 `docs/evidence/`，纳入版本管理），或删除引用并以当前代码事实替代；`check-doc-links.py` 必须零断链。
2. **统一模板要素**：所有受控文档强制包含文档 ID、SemVer、状态、责任角色、代码基线、上下游引用、关联工件与版本记录表；模板本身以 `docs/engineering/document-templates.md` 为准，不另立新格式。本文与同批两份文档即按此格式产出。
3. **基线与事实校准**：文档 `baseline` 必须指向可达提交；对不可对账的历史基线，统一重签为当前提交并在版本表说明；`docs/design/README.md` 第 84 行关于追溯工具根目录的过期表述一并修正。

轻量化裁剪原则：每阶段只保留“最小决策信息集”——目标、约束、决策、证据、风险、验收；不复制 Schema、路由、错误码、环境变量全量清单，链接到注册表与生成物。

## 11. 非目标、替代方案与风险

非目标：不拆分微服务；不引入 ORM；不改 PostgreSQL 基线；不重写协议实现（OAuth2/OIDC/SAML/CAS/SCIM/LDAP）；不新增业务模块（含国家网络身份认证能力）；不做大爆炸式前端重写。

已否决的替代方案：全仓 `any` 清零（成本高、收益低，改为允许清单）；Provider 三表物理合并（迁移风险高于收益，改为统一写入路径 + 端口）；前端整体换框架（与“不新增模块、统一体验”目标冲突）。

主要风险与缓解：统一写入路径期间存在双写校验窗口，需并行运行并保留回退开关；`noUncheckedIndexedAccess` 开启会在 `pages` 产生较大改动面，按目录分批并保持每批可编译；文档证据迁移会改变大量 `related` 字段，需一次性批量修正并跑链接门禁；覆盖率从 38% 提升到 60% 需要真实补测，不能靠阈值调整。

## 12. 需求与设计映射

| 设计主题 | 关联需求族 | 说明 |
|---|---|---|
| Provider 统一入口 | PROV-001～009 | 配置、能力元数据、测试连接、密钥状态与轮换 |
| 用户资料一致性 | USER-001～021 | 自助资料与管理面资料同源 |
| 登录注册与品牌 | AUTH 族、FE 族 | 认证入口交互与前端一致性 |
| 持久层与迁移 | INFRA 族、DATA 族 | 仓储抽象、迁移与数据完整性 |
| 安全审计 | SEC 族 | 四大维度基线与证据 |

上述编号均为 `docs/requirements/` 中的既有定义，本文只做映射，不改写语义。

## 13. Casdoor 对标：可借鉴与不可借鉴

对标基线为 `casdoor/casdoor` 的 `80c7d3f`（2026-12-14 上游浅克隆；**该 SHA 属于上游 Casdoor 仓库而非本仓，在本仓 git 中不可解析属预期**，原始只读浅克隆与对标摘录为仓外过程证据），只读取其结构与代码事实，不复制其代码与配置命名。

### 13.1 可借鉴的四点

| 借鉴点 | Casdoor 事实 | 本项目对应决策 |
|---|---|---|
| 单表 + 类型判别承载多类 Provider | `object/provider.go` 的 `Provider` 结构体用 `Category`/`Type`/`SubType` 区分全部供应商，不按类型建表 | 保留既有 9 张表（物理合并风险高），但用 `provider-fields.yaml` + `NativeStore` 端口统一写入路径，达到同等“单一入口”效果 |
| 应用级品牌配置驱动登录页 | `object/application.go` 的 `FormCss`、`FormCssMobile`、`FormBackgroundUrl`、`SigninItems`、`SignupItems`、`SigninMethods` | 本项目 `applications` 与 `app_form_config` 已有同构字段，决策是把解析收敛为 `Branding` 投影，不再各页各读 |
| 登录项可编排 | 登录页按 `signinItems` 数组渲染并可增删排序 | 本项目 `web/src/shared/lib/auth-signin-items.ts` 已是同构实现，继续沿用并按品牌投影统一默认值 |
| 独立协议与连接器目录 | `ldap/`、`scim/`、`radius/`、`idp/`、`notify/` 等按能力分目录 | 与既有 `internal/domain`、`internal/infra` 分域一致，无需调整 |

### 13.2 明确不借鉴的四点

| 反模式 | Casdoor 事实 | 本项目约束 |
|---|---|---|
| 巨型类型分支表单 | 原 ProviderEditPage 巨型组件 1,997 行（重构前路径，已拆分），含 91 处 `type ===` 分支 | 前端表单由 `provider-fields.yaml` 驱动渲染，禁止按类型堆叠分支 |
| 巨型登录页 | `web/src/pages/auth/LoginPage.tsx` 1,986 行，含 4 处 `as any` | 本项目已按 Controller/View 拆分，继续禁止 `any` 与 `as any` |
| 无严格分层 | 顶层为 `controllers/object/routers/service/util`，无依赖方向约束 | 保持 `domain → app → infra → transport` 单向依赖与模块边界门禁 |
| 无声明式结构源 | 结构由 xorm 结构体标签反向定义 | 保持 `contracts/schema/*.yaml` 为唯一结构事实源与生成式迁移 |

结论：Casdoor 的价值在“产品结构与配置模型”，不在“实现组织方式”。本项目已具备更强的分层、声明式契约与门禁体系，对标时应取前者、拒绝后者。
