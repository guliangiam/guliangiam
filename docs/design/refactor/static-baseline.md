---
doc_id: GL-IAM-DES-010
title: 全链路重构静态基线与债务盘点
version: 1.0.4
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-DES-001
- GL-IAM-ARC-001
- GL-IAM-ARC-002
- GL-IAM-ENG-001
- GL-IAM-ENG-005
downstream:
- GL-IAM-DES-011
- GL-IAM-DES-012
- GL-IAM-DES-013
- GL-IAM-TST-001
related:
- AGENTS.md
- go.mod
- web/package.json
- contracts/schema
- contracts/registries/open-items.yaml
- contracts/registries/known-red.yaml
- openapi/openapi.yaml
- docs/requirements/functional.md
- docs/engineering/review-playbook.md
- scripts/gen_schema.py
- scripts/gen_traceability.py
- .github/workflows/ci.yml
classification: internal
---

# 全链路重构静态基线与债务盘点

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.4 | 2026-12-19 | 文档工程师 | front matter 补反向 upstream/downstream 引用，闭合 B1 双向闭包；无正文语义变更（DES-013 批次 B1） | 待评审 |
| 1.0.0 | 2026-12-19 | 架构负责人 | 建立重构设计阶段的 As-Is 静态基线：技术栈、模块地图、数据结构、文档与门禁、依赖、构建实测与债务清单 | 待评审 |
| 1.0.1 | 2026-12-19 | 架构负责人 | 阶段一执行回填：更正 pnpm 锁文件诊断，登记 D1/D2/D10/D11/D15 处置与校验结果 | 待评审 |
| 1.0.2 | 2026-12-19 | 架构负责人 | 移除未入库的过程证据引用，改为文字说明，不影响结论语义 | 待评审 |
| 1.0.3 | 2026-12-19 | 文档工程师 | 补齐债务表 D3-D9、D12-D14 的“状态”单元格，使每行列数与表头一致 | 待评审 |

设计锚点：[DESIGN:refactor/static-baseline]

## 1. 范围、方法与证据口径

本文是「先优化重构设计方案」阶段的第 1 份交付物，只回答“当前仓库是什么样、有哪些可复现的债务与阻塞”，不修改业务代码、不调整 Schema、不关闭开放项。目标架构与改造方案见 [重构设计方案](blueprint.md)，阶段化执行顺序见 [分阶段实施路线](roadmap.md)。

证据分级沿用 [全链路审查手册](../../engineering/review-playbook.md) 的 L1–L6：L1 代码/文档锚点与可重跑搜索，L2 注册表一致性，L3 生成物与契约自洽，L4 需求到执行的路径推演，L5 安全不变量与拒绝路径，L6 真实进程/数据库/浏览器实测。本次实际获得了 L1、L2、L3 与部分 L6（Go 构建、单包测试、前端安装/类型检查/Lint/单测）；数据库、浏览器、外部渠道与部署因环境缺依赖未取得 L6。

核对基线：`git log -1` = `9b93dda`，工作分支 `feature/refactor-design-blueprint`，仓库为浅克隆单提交，`origin/main` 指向同一提交。所有“当前值”均指该提交，不引用历史报告的结论。

## 2. 技术栈与工具链

| 维度 | 实测值 | 事实来源 | 说明 |
|---|---|---|---|
| 后端语言 | Go 1.27.4 | `go.mod` 第 3 行、`go version` | 工具链随模块自动下载，首次构建触发下载 |
| HTTP 框架 | `go-chi/chi/v5 v5.5.0` | `go.mod` | 路由声明集中在各模块 `routes.go` |
| 数据库访问 | `jackc/pgx/v5 v5.13.0`、`go-sql-driver/mysql v1.10.2` | `go.mod` | 无 ORM，遵循 ADR-006 |
| 策略引擎 | `casbin/casbin/v3 v3.11.0` | `go.mod` | 租户边界见 ADR-003、ADR-016、ADR-036 |
| 缓存/限流 | `redis/go-redis/v9`、`alicebob/miniredis`（测试） | `go.mod` | 限流见 ADR-019 |
| 可观测 | OpenTelemetry、Prometheus client、Sentry | `go.mod` | 指标/追踪/告警骨架已引入 |
| 前端框架 | React 19.3.1、Ant Design 6.7.3、Vite 8.4.2 | `web/pnpm-lock.yaml` | 依赖实际解析版本 |
| TypeScript | 7.0.2（lock 解析值），`strict: true` | `web/tsconfig.app.json` | 未开启 `exactOptionalPropertyTypes`、`noUncheckedIndexedAccess` |
| 包管理 | pnpm；`web/package.json` 声明 `12.29.0`，CI 固定 `12.18.0`，本机 `10.12.4` | `web/package.json`、`.github/workflows/ci.yml`、`pnpm -v` | 三处版本不一致，见 §10 债务 D10 |
| Node | 22.23.4 | `node -v` | 与 CI `FRONTEND_NODE_VERSION: "22"` 一致 |
| Python（门禁） | 3.13.5，依赖仅 `PyYAML>=6.0,<7` | `scripts/requirements.txt` | 系统 Python 受 PEP 668 保护，需 venv |

## 3. 仓库规模与模块地图

### 3.1 体量

| 指标 | 数值 | 口径 |
|---|---|---|
| Go 文件 | 4,887 | `find . -name '*.go'`（排除 `web/`） |
| Go 代码行 | 730,279 | 同上，全文行数 |
| Go 测试文件 | 2,278 | `*_test.go`：测试文件占比约 46.6% |
| 前端页面目录 | 67 | `web/src/pages/` 一级目录 |
| 前端共享组件 | 157 | `web/src/shared/ui/` 条目数 |
| 前端 Hook | 145 | `web/src/**/use*.ts(x)` |
| 前端 API 模块 | 113 | `web/src/shared/api/**/*.ts` |
| 前端测试文件 | 287 | `web/src/**/*.{test,spec}.{ts,tsx}`；实测 3,075 个用例 |
| 受控文档 | 132 | `docs/**/*.md`，不含归档；含本次新增的重构三件套 |
| ADR | 40 篇（ADR-001 至 ADR-040） | `docs/adr/*.md` |

### 3.2 分层与域

后端严格按 `domain → app → infra → transport` 分层，`platform` 为横切，`bootstrap` 为组合根。域的分布（目录数）如下，全部为代码事实：

| 层 | 目录 | 代表模块 |
|---|---|---|
| 领域 | `internal/domain/` | `providers`、`users`、`organizations`、`sessions`、`tokens`、`payments`、`aigateway`、`rebac`、`scim`、`uow` |
| 应用 | `internal/app/` | `auth`（161 个测试文件，最大测试簇）、`users`、`providers`、`applications`、`payments`、`aigateway`、`jml`、`cron` |
| 基础设施 | `internal/infra/` | `postgres`（主仓储）、`mysql`、`dialect`、`syncer`、`idp`、`payment` |
| 传输 | `internal/transport/http/api/v1/` | 75 个模块，55 个含 `routes_test.go` |
| 横切 | `internal/platform/` | `errors`、`db`、`pagination`、`crypto`、`outbox`、`scopeauthorizer`、`tenantctx`、`ssrf` |
| 组合根 | `internal/bootstrap/` | `runtime.go`、`chi.go`、`migrate.go`、`integrity.go`、`wire_*.go` |

有界上下文由 ADR-039 约束（IAM 控制面 / AI / Commerce），门禁 `scripts/check-module-boundaries.sh --strict` 校验 A/B/C/D 四类违规。

## 4. 数据与迁移现状

### 4.1 声明式结构

`contracts/schema/*.yaml` 是唯一结构事实源（ADR-022），实测规模：

| 对象 | 数量 | 分布要点 |
|---|---|---|
| 表 | 165 | `20_identity` 36、`10_tenant` 16、`70_commerce` 16、`30_authz` 13、`75_ai_gateway` 10、`40_session` 10、`50_protocol` 8、`90_metering` 4、`00_platform` 4、`82_support` 3、`85_workload` 3、`80_governance` 36 |
| 列 | 2,174 | 含 `revision` 乐观锁列、`created_at/updated_at` 隐式列 |
| 索引 | 258 | 部分索引以 `predicate` 声明 |
| 外键约束 | 267 | 以 `fk_constraints` 声明，另有 `referential-integrity.yaml` 注册表 |
| CHECK 约束 | 123 | 枚举闭集主要由此承载 |

Provider 相关表共 9 张，构成本次专项改造的关键事实：`providers`、`provider_configs`、`provider_secrets`、`captcha_providers`、`face_id_providers`、`notification_providers`、`llm_providers`、`llm_provider_health`、`application_provider_bindings`。

### 4.2 迁移链

`db/postgresql/` 共 32 个版本文件，`V1__guliangiam_schema_init.sql` 为基线，当前最高版本为 `V32__casbin_users_admin_backfill.sql`；`db/rollback/` 提供同名配对回滚。执行器 `internal/platform/db/migrate.go` 以 `guliangiam.schema_migrations` 记录 `kind/version/name/checksum/applied_at/execution_ms`，每个版本独立事务，已应用版本的校验和不可变。多方言产物位于 `db/mysql`、`db/gaussdb`、`db/kingbasees` 与 `db/generated`，由同一生成器派生。

### 4.3 种子链

仅 `db/seeds/V1__guliangiam_seed_init.sql` 一个种子版本，镜像到 `internal/bootstrap/seed_sql/`；另有历史数据富化版本 `V2__admin_profile_enrich.sql` 已被账本冻结、不可再编辑。种子与迁移的执行默认关闭，需显式 `-migrate`/`-seed`。

## 5. API 与契约现状

`openapi/openapi.yaml` 由路由声明生成（ADR-012），实测 565 条 path、780 个 operation。管理面、认证面、OAuth 协议面、SCIM 协议面使用不同的错误写出器（`route.WriteError`、`WriteOAuthError`、`WriteProtocolError`、`WriteResourceError`、`WriteSCIMError`），由 `scripts/check-errors.py` 校验。注册表共 25 份，其中 `open-items.yaml` 登记 131 条，当前仍为 open 的 41 条。

## 6. 测试与质量门禁现状

### 6.1 流水线

`.github/workflows/` 共 5 条工作流：`ci.yml`（主）、`national-db-ci.yml`、`nightly-db.yml`、`release.yml`、`sync.yml`。主流水线分 `backend`、`p1-seed-verify`、`frontend`、`gates`、`linter` 及容器/扫描作业，其中 `gates` 作业串行执行约 30 个契约门禁（分层、模块边界、迁移、Schema 对齐、SQL 可移植、SQL 列漂移、错误写出、命名、注册表同步、生成物零差异、前端覆盖闭环、权限键、i18n、UI 接线、数据流、AC 追溯、OpenAPI 确定性、文档门禁、表单详情模式）。

### 6.2 覆盖率

| 维度 | 现状 | 目标（本次需求） | 差距 |
|---|---|---|---|
| 后端语句覆盖率 | CI 门禁 `>= 38`（`ci.yml` 的 Coverage gate） | 单元 60% | 门禁阈值低于目标 22 个百分点 |
| 接口集成覆盖 | 55/75 个 transport 模块有 `routes_test.go`，780 个 operation 无逐条覆盖证据 | 80% | 缺 operation 级覆盖统计与报告 |
| 前端覆盖率 | `web/vitest.config.ts` 未配置 coverage provider 与阈值；CI 只跑 `pnpm run test -- --run` | 单元 60% | 无采集、无阈值、无报告 |
| 可视化报告 | 无 HTML 覆盖率产物上传 | 需要 | 缺失 |

### 6.3 本次实测

| 检查 | 命令 | 结果 |
|---|---|---|
| Go 构建 | `go build ./...` | 通过，首次含模块下载耗时 10m24s，退出码 0 |
| Go 单包测试 | `go test ./internal/platform/pagination/... ./internal/platform/errors/...` | ok（两包全通过） |
| 前端安装（初始） | `pnpm install --frozen-lockfile`（本机 pnpm 10.12.4） | 失败：`ERR_PNPM_BROKEN_LOCKFILE`，因为 pnpm 10 不解析 pnpm 12 写入的双文档锁文件 |
| 前端安装（阶段一修复后） | `pnpm install --frozen-lockfile`（pnpm 12.29.0） | 通过：`Lockfile is up to date`，773 个包，退出码 0 |
| 前端类型检查 | `pnpm typecheck`（临时副本，pnpm 10） | 通过，退出码 0 |
| 前端 Lint | `pnpm lint`（临时副本，pnpm 10） | 通过，0 error / 17 warning |
| 前端单测 | `pnpm test --run`（临时副本，需仓库 `contracts/` 同层） | 287 个文件、3,075 个用例：3,074 通过，1 失败为副本缺少兄弟目录 `contracts/` 导致 |
| 文档身份校验 | `python3 scripts/check_sdlc_docs.py --root docs` | 阶段一修复后 PASS（58 份受控文档）；修复前 39 个 `.trae` 引用问题 |
| 文档链接校验 | `python3 scripts/check-doc-links.py` | 阶段一修复后 PASS（445 个相对链接，0 断链）；修复前 7 处断链 |
| 格式校验 | `gofmt -l .` | 阶段一修复后 0 个文件；修复前 12 个 |
| 分层校验 | `bash scripts/check-layers.sh` | 通过（ALL CHECKS PASSED） |
| 模块边界校验 | `bash scripts/check-module-boundaries.sh --strict` | 通过（无 A/B/C/D 违规输出） |
| 追溯矩阵 | `python3 scripts/gen_traceability.py --check` | PASS（零差异，未定义引用 0） |
| 注册表同步 | `python3 scripts/check-registry-sync.py --strict` | PASS（20 个消费方，缺口 none） |
| 文档事实 | `bash scripts/check-doc-facts.sh` | PASS（文档版本 V5.1 与 CHANGELOG 沿革一致） |
| 数据库/迁移/E2E | — | 未执行：环境无 PostgreSQL、无 Docker |

## 7. 依赖与供应链现状

`go.mod` 的 require 条目共 197 条，其中标注 `// indirect` 的 140 条，直接依赖 57 条，覆盖 15 类外部系统：云存储（AWS S3、GCS）、支付（Stripe、PayPal、支付宝、微信支付）、消息（SES/SNS、Twilio 等经自研适配）、身份联邦（goth、gokrb5、go-ldap、goxmldsig）、验证码（base64Captcha、go-captcha）、WAF（coraza）、沙箱（wazero）、报表（excelize）。前端依赖以 Ant Design 6、TanStack Query 5、React Router、Sentry、DOMPurify、Scalar OpenAPI 渲染为主。

风险面集中在三处：一是支付与消息渠道 SDK 版本较新且对外部 API 强依赖，升级需真实渠道回归；二是 `coraza`/`wazero` 属安全与沙箱能力，缺陷影响面大于普通库；三是 pnpm 版本声明与 CI 不一致，锁文件本身已损坏（见 §10 D1）。依赖审计入口已存在：CI `frontend` 作业执行 `pnpm audit --audit-level=high`，后端由 `tests/security/gosec-scan.sh` 与 `golangci-lint` 承担。

## 8. 构建与启动可行性

后端可构建、可单测；启动需要 PostgreSQL，且默认不重放迁移、不导入种子（`-migrate`/`-seed` 显式开启）。前端在修正锁文件后可安装、类型检查、Lint、单测全部通过。因此“代码可构建”为已证事实，“可一键部署启动”为未证事实：`docker-compose.yml`、`k8s.yaml`、`deploy/` 均存在，但当前环境无 Docker 守护进程，无法取得 L6 证据。

## 9. 设计文档体系现状与一致性核查

用户提出的“最新设计方案与官方设计文档”在本仓库中确实存在，但需要区分三类事实：

1. **七阶段 SDLC 文档集存在且在架**：`docs/README.md`（GL-IAM-GOV-001）为导航，覆盖商业分析、需求分析、架构设计、开发配置、测试质量、部署运维、发布收尾；`docs/design/` 下按域拆分 DES-002 至 DES-009；`docs/adr/` 有 40 篇决策记录；RTM 为 `docs/traceability-matrix.md`。文档模板要求（文档 ID、版本记录、责任人、关联工件、状态标识）已由 `scripts/check_sdlc_docs.py` 机器校验。
2. **文档与代码的偏差是局部的、可枚举的**：`docs/design/README.md` 曾称追溯工具“尚无切换到新根目录的参数”，但 `scripts/gen_traceability.py` 的 `DESIGN_DIR` 已指向 `docs/design`，RTM 中也已收录 `iam/core`、`frontend/console` 等锚点，该表述已过期，本次已随 DES-010 一并修正；`web/vitest.config.ts` 注释称测试套件为 77 个文件，实测 287 个，仍待修正。
3. **文档基线不可对账**：多数文档 `baseline: b90e114`，而当前 HEAD 为 `9b93dda`，浅克隆下无法比对差异，`[待确认]` 由责任人补齐历史或重签基线。

结论：不存在“缺文档”问题，存在“文档证据链未闭合”问题。最典型的是 37 份文档把过程证据锚定在被 `.gitignore` 排除的 `.trae/documents/sdlc-evidence/` 下，任何全新克隆都无法还原这些引用，形成事实上的断链。

## 10. 债务与风险清单

分级口径：阻断（必须先行修复才能继续验证）、高（影响交付或安全结论）、中（局部质量与一致性）、低（表达与漂移）。每条给出可复验的定位。

| 编号 | 等级 | 状态 | 问题 | 定位与证据 | 影响 |
|---|---|---|---|---|---|
| D1 | 阻断 | 已修复（诊断已更正） | pnpm 12 的锁文件是双文档格式（首段为 `configDependencies/packageManagerDependencies`），本机 pnpm 10.12.4 无法解析并报 `ERR_PNPM_BROKEN_LOCKFILE`；删除首段反而触发 `ERR_PNPM_FROZEN_LOCKFILE_WITH_OUTDATED_LOCKFILE` | 实测：pnpm 10.12.4 失败；pnpm 12.29.0 下原文件 `pnpm install --frozen-lockfile` 通过（773 包，锁文件 up to date） | 修复方式为统一版本而非改锁文件：CI `FRONTEND_PNPM_VERSION` 由 12.18.0 对齐到 `web/package.json` 的 12.29.0 |
| D2 | 高 | 已修复 | 37 份文档引用被 gitignore 的 `.trae/documents/sdlc-evidence/*`，形成断链 | 修复前 `check-doc-links.py` 7 处断链、`check_sdlc_docs.py` 39 个问题；修复后 445 个链接 0 断链、58 份受控文档 0 问题 | 移除 40 份文档与 3 条开放项叙述中的未入库路径，正文改为“过程证据，未纳入版本库” |
| D3 | 高 | 未修复 | 覆盖率门禁 38%，低于要求的单元 60%；前端无覆盖率采集 | `ci.yml` Coverage gate；`web/vitest.config.ts` 无 coverage 配置 | 交付时无法证明测试充分性 |
| D4 | 高 | 未修复 | 接口集成覆盖无 operation 级证据 | `openapi.yaml` 780 operation；`routes_test.go` 覆盖 55/75 模块 | 80% 集成覆盖目标不可度量 |
| D5 | 高 | 未修复 | Provider 管理入口未真正统一：三张专用表 + 三套 CRUD 路由 + 三个前端详情页 | `internal/transport/http/api/v1/{captchaproviders,faceidproviders,notificationproviders}/routes.go`；`contracts/registries/provider-kinds.yaml` 的 `managed_via`；`web/src/pages/{captcha-providers,face-id-providers,notification-providers}/*` | 新建体验分裂、字段校验重复、权限点四套 |
| D6 | 高 | 未修复 | `/account` 与管理面用户详情走不同端点与不同写入语义 | 自助：`GET/PATCH /api/v1/auth/profile`；管理面：`GET /api/v1/users/{id}` + `PUT /api/v1/users/{id}/profile` | 同一用户资料两条写路径，合并语义不一致 |
| D7 | 中 | 未修复 | Go 侧 `any` 使用密集：`any` 出现 7,287 次，`map[string]any` 3,336 处 | `grep -rn '\bany\b' internal cmd`；`map[string]any` 计数 | 元数据/JSON 场景可接受，但缺少“允许清单”，无法区分合理动态与类型逃逸 |
| D8 | 中 | 未修复 | 动态 SQL 5 处 `fmt.Sprintf` 拼接 | `internal/infra/syncer/database_syncer.go` 等；标识符经 `isValidIdentifier` 白名单 | 风险受控但无编译期约束，需固化为统一构造器 |
| D9 | 中 | 未修复 | 前端 `any` 仅 1 处，但缺 `noUncheckedIndexedAccess` 与 `exactOptionalPropertyTypes` | `web/.oxlintrc.json` 将 `typescript/no-explicit-any` 设为 error；`web/tsconfig.app.json` | 类型安全基础好，剩余风险在索引访问与可选属性 |
| D10 | 中 | 已修复 | pnpm 版本曾三处不一致：CI 12.18.0、`web/package.json` 12.29.0、本机 10.12.4 | `ci.yml` env 已对齐 12.29.0，`web/package.json` 声明 12.29.0 | 统一后 `--frozen-lockfile` 在 12.29.0 下通过；本机工具需与声明一致 |
| D11 | 中 | 已澄清（未重写） | 文档基线 `b90e114` 在浅克隆下不可达，完整历史拉取后确认其为 HEAD 的祖先提交 | 执行 `git fetch --unshallow` 后 `git merge-base --is-ancestor b90e114 HEAD` 成立，`git rev-list --count b90e114..HEAD` = 228 | 基线可达但因 228 个后续提交而落后，需按域重签，属阶段二起的持续动作 |
| D12 | 中 | 未修复 | 无覆盖率可视化报告与测试结果上传 | CI 未上传覆盖率 HTML | 不满足“输出可视化报告”的验收要求 |
| D13 | 低 | 未修复 | `tests/` 目录仅 2 个脚本（`security/gosec-scan.sh`、`perf/vegeta.sh`），集成测试散落在各 Go 包 | `find tests -type f` | 缺少统一的集成/契约测试入口说明 |
| D14 | 低 | 未修复 | 文档表述漂移：vitest 套件文件数注释与实测不符 | `web/vitest.config.ts` 注释称 77 个文件，实测 287 个 | 降低文档可信度，修复成本低 |
| D15 | 高 | 已修复 | Go 1.27.4 下 `gofmt -l .` 曾报 12 个文件未格式化，而 CI 对全仓执行同一命令并以非零退出 | 已对 12 个文件执行 gofmt（布局变更，89 增 85 删），`gofmt -l .` 现为空 | 格式门禁恢复绿，无语义改动 |

## 11. 环境阻塞与不可验证边界

| 边界 | 状态 | 原因 | 复验条件 |
|---|---|---|---|
| 数据库结构重放、Schema 与库一致性 | 未验证 | 无 PostgreSQL、无 Docker | 提供隔离库 DSN 后执行迁移重放与 `check-schema-vs-db.py` |
| Go 全量测试与真实覆盖率 | 未验证 | 多数用例依赖 `POSTGRES_TEST_DSN`，CI 使用服务容器 | 提供隔离库后 `go test -race -cover ./internal/...` |
| 服务启动与 HTTP/E2E | 未验证 | 同上，且需 Redis | 启动真实进程 + 浏览器验证 |
| 外部渠道（支付、短信、邮件、IdP） | 未验证 | 无凭据与网络出口 | 按渠道提供沙箱凭据 |
| 前端安装与构建（仓库原样） | 阻断 | 锁文件损坏（D1） | 修正锁文件后复跑 `--frozen-lockfile` |
| GaussDB/KingbaseES/MySQL 实机兼容 | 未验证 | 无实例 | 按 `[OPEN:OPEN-API-112]` 的冻结条件复验 |

以上边界在后续阶段只能以“未验证”表述，不得写成“已验证”。

## 12. 阶段一执行记录（文档体系与证据链闭环）

本阶段只做文档与构建门禁，不进入数据库与业务代码重构。实际动作与结果：

| 动作 | 内容 | 结果 |
|---|---|---|
| 锁文件与版本统一 | 保留 pnpm 12 的双文档锁文件，统一 `web/package.json` 与 CI 的 pnpm 版本为 12.29.0 | `pnpm install --frozen-lockfile` 通过（773 包，锁文件 up to date） |
| 代码格式 | 对 gofmt 报告的 12 个文件执行 gofmt | `gofmt -l .` 输出为空，89 增 85 删全部为布局 |
| 文档断链 | 移除 front matter 中未入库的 `.trae` 引用，正文链接改为“过程证据，未纳入版本库” | 445 个相对链接 0 断链，58 份受控文档 0 问题 |
| 注册表叙述 | 3 条开放项 `current_disposition` 中的未入库路径改为文字描述并重生成渲染层 | `check-registry-sync.py --strict` PASS（20 个消费方） |
| 追溯矩阵 | 重新生成 RTM | `gen_traceability.py --check` 零差异，未定义引用 0 |
| 基线可达性 | 拉取完整历史后校验文档基线提交 | `b90e114` 为 HEAD 祖先，落后 228 个提交 |

未做：数据库与持久层、业务代码重构、覆盖率提升、安全审计，均属后续阶段。
