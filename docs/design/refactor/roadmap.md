---
doc_id: GL-IAM-DES-012
title: 分阶段实施路线与质量门禁
version: 1.0.4
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-DBD-006
- GL-IAM-DBD-007
- GL-IAM-DES-001
- GL-IAM-DES-010
- GL-IAM-DES-011
- GL-IAM-ENG-005
downstream:
- GL-IAM-DES-013
- GL-IAM-REL-001
- GL-IAM-TST-001
related:
- docs/design/refactor/blueprint.md
- docs/design/refactor/static-baseline.md
- docs/engineering/ci-cd-and-quality-gates.md
- docs/engineering/review-playbook.md
- docs/testing/test-strategy.md
- docs/testing/test-plan.md
- docs/release/release-plan.md
- .github/workflows/ci.yml
- scripts/verify-docs.sh
- contracts/registries/known-red.yaml
- contracts/registries/open-items.yaml
classification: internal
---

# 分阶段实施路线与质量门禁

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.4 | 2026-12-19 | 文档工程师 | 字段能力注册表 `provider-fields.yaml` 已由 `a4b78f1` 落地，清除失效的（待建）标记 | 待评审 |
| 1.0.2 | 2026-12-19 | 文档工程师 | front matter 补反向 upstream/downstream 引用，闭合 B1 双向闭包；无正文语义变更（DES-013 批次 B1） | 待评审 |
| 1.0.3 | 2026-12-19 | 文档工程师 | upstream 补 DBD-007，闭合 DB 接管计划的上下游互指 | 待评审 |
| 1.0.0 | 2026-12-19 | 架构负责人 | 按“文档体系 → 数据库持久层 → 全量重构 → 专项优化 → 测试与 CI → 四大安全审计 → 四维自检验收”拆分阶段、验收与提交计划 | 待评审 |
| 1.0.1 | 2026-12-19 | 文档工程师 | 补入 DES-001 上游引用，闭合 DES-001 到 DES-012 的双向追溯 | 待评审 |

设计锚点：[DESIGN:refactor/roadmap]

## 1. 路线总则

### 1.1 阶段顺序不可交换

七个阶段存在硬依赖：文档体系不闭合则后续验收无追溯锚点；持久层不统一则代码重构会反复改同一批仓储；专项优化依赖统一写入路径；覆盖率提升依赖重构后的可测结构；安全审计依赖稳定实现；四维自检只能最后做。任何阶段跳步都会把返工成本推给后一阶段。

### 1.2 每阶段的固定要素

每个阶段必须产出六项内容：范围与涉及文件、验收标准（可机器判定）、测试与覆盖率策略、提交计划（批次与信息）、风险与依赖、未验证边界。缺任一项不得进入下一阶段。

### 1.3 提交纪律

使用独立工作分支（当前为 `feature/refactor-design-blueprint`，后续阶段各自开分支：`feature/refactor-persistence`、`feature/refactor-provider-unified`、`feature/refactor-profile-sync`、`feature/refactor-auth-branding`、`feature/refactor-test-ci`、`feature/refactor-security-audit`）。提交遵循 Conventional Commits，scope 用 kebab-case；每批只 stage 明确文件，禁止 `git add -A`；每批独立验证、独立报告；不推送远端，不绕过 hooks。

### 1.4 全局门禁基线

每批至少执行：`go build ./...`、`go vet ./...`、`go test ./... -count=1`（无库时限定可跑包并声明）、`bash scripts/check-layers.sh`、`bash scripts/check-module-boundaries.sh --strict`、`bash scripts/check-migrations.sh`、`python3 scripts/check_sdlc_docs.py --root docs`、`python3 scripts/check-doc-links.py`。涉及前端再加 `pnpm typecheck/lint/format:check/test --run/build`。`known-red.yaml` 基线只降不升，任何调整须同批写 `CHANGELOG.md`。

## 2. 阶段一：文档体系与基线闭合

范围：闭合被 `.trae/` 排除的证据引用，重签文档基线，修正过期表述，补齐重构设计三件套的导航与追溯。

涉及文件：`docs/design/refactor/*`（新增）、`docs/design/README.md`、`docs/README.md`、`docs/engineering/document-templates.md`（如需补充模板要素）、引用 `.trae/documents/sdlc-evidence/*` 的 37 份文档、`docs/traceability-matrix.md`（生成物，经 `gen_traceability.py` 重生成）、`CHANGELOG.md`。

主要动作：把仍有效的证据迁入仓库受控目录并在文档中改指向；失效证据删除引用并改引当前代码锚点；`baseline` 统一为可达提交；修正 `web/vitest.config.ts` 的套件规模注释；修复 `gofmt` 报告的 12 个文件格式差异，使格式门禁与当前 Go 工具链一致。

验收标准：`check-doc-links.py` 零断链；`check_sdlc_docs.py --root docs` 零问题；`gen_traceability.py --check` 零差异；`gofmt -l .` 输出为空；每份受控文档含文档 ID、版本记录、责任人、关联工件、状态。

测试与覆盖率策略：本阶段不涉及代码覆盖率；以文档门禁替代表达性验证，新增锚点必须可被 RTM 收录。

提交计划：一批 `docs(refactor): add as-is baseline and target blueprint`；一批 `docs(governance): close sdlc evidence references and rebase document baseline`；一批 `style: apply gofmt for Go 1.27 anonymous interface layout`；一批 `chore(docs): regenerate traceability matrix`（仅生成物）。

风险与依赖：证据迁移会触碰大量 `related` 字段，需一次性批量改并跑链接门禁；历史证据若确认仅存于已删除目录，必须降级为“未验证”表述而不是伪造路径。

## 3. 阶段二：数据库与持久层

范围：引入 `querykit`，收敛 list/count 谓词，统一批量写入，固化标识符白名单与迁移预演能力。

依赖文档：数据库接管与差距登记见 `../database/gap-register.md`（DBD-006，DB 分支合入后生效）；迁移预检与本阶段验收口径以其为准。

涉及文件：`internal/infra/postgres/querykit/*`（新增）、`internal/infra/postgres/**`（逐个仓储改造）、`internal/infra/dialect/*`、`internal/platform/pagination/*`（复用不重写）、`internal/infra/syncer/database_syncer.go`、`cmd/migrate/*`、`scripts/check-sql-columns.py`、`scripts/check-fk-coverage.py`、`scripts/gen_schema.py`。

主要动作：先在小范围仓储（如 `internal/infra/postgres/audit`、`outbox`）试点 `querykit` 并用单测证明 list 与 count 谓词一致；再按域批量替换；`syncer` 的动态标识符改走 `querykit.Ident`；新增 `migrate plan`、`migrate verify`；补齐外键支撑索引。

验收标准：仓储内 `fmt.Sprintf` SQL 为 0（允许清单除外）；所有列表端点使用统一分页；`check-sql-columns.py`、`check-sql-portability.sh`、`check-fk-coverage.py` 全绿；迁移重放两次幂等。

测试与覆盖率策略：`querykit` 单测覆盖每类操作符、空值、越界分页、非法列名拒绝；仓储改造配套表驱动测试；数据库用例在提供隔离库后跑 `-p=1` 串行；无库时以 `sqlmock` 与生成 SQL 快照替代，并标注未验证边界。

提交计划：`refactor(infra): introduce querykit and migrate audit repositories`；`refactor(infra): migrate provider and user repositories to querykit`；`feat(migrate): add plan and verify subcommands`；`test(infra): add query predicate parity tests`。

风险与依赖：依赖隔离数据库才能证明真实 SQL 正确性，当前环境缺 PostgreSQL，属于阶段阻塞项；大批量仓储替换需按域分批，避免单批 diff 超过评审阈值。

## 4. 阶段三：全量代码重构与标准化

范围：按域逐个收敛重复实现、消除类型逃逸、统一错误码来源，保持行为不变。

涉及文件：`internal/domain/**`（去除业务字段的 `map[string]any`）、`internal/app/**`、`internal/transport/**`（DTO 去 `any`）、`internal/platform/errors/*` 与 `contracts/registries/errors.yaml`、`web/src/shared/api/**`、`web/tsconfig.app.json`、`web/.oxlintrc.json`、`contracts/registries/type-safety.yaml`（新增）。

主要动作：错误码生成器落地并替换字面量；领域层引入结构体承载原动态字段；前端分批开启 `exactOptionalPropertyTypes` 与 `noUncheckedIndexedAccess`（先 `shared/`，再 `pages/`）；禁止 `as unknown as`；清理未使用导出与死代码。

验收标准：领域层 `map[string]any` 为 0；transport 层 `any` 为 0；前端 `any`、`as any`、`@ts-ignore` 均为 0；`check-errors.py` 与错误码同步门禁全绿；`type-safety.yaml` 与实测数量一致。

测试与覆盖率策略：每个域重构前后跑该域单测确保行为等价；错误码替换需补异常路径用例；前端严格开关按目录推进，每批必须 `typecheck` 通过后再进入下一目录。

提交计划：按域拆分，例如 `refactor(domain): replace dynamic metadata with typed structs`、`refactor(errors): generate error codes from registry`、`refactor(web): enable exactOptionalPropertyTypes in shared`。

风险与依赖：严格开关会暴露大量既有隐式假设，需预留“先修类型不改行为”的独立批次；错误码生成涉及前后端同步，必须同一批完成。

## 5. 阶段四：专项优化

范围：Provider 统一入口、用户资料同步、登录注册与界面定制体验。三项可并行但各自独立分支与验收。

涉及文件：`internal/app/providers/*`、`internal/transport/http/api/v1/{providers,captchaproviders,faceidproviders,notificationproviders}/*`、`contracts/registries/provider-fields.yaml`（新增）、`contracts/registries/provider-kinds.yaml`、`internal/domain/users/*`、`internal/app/users/*`、`internal/transport/http/api/v1/users/*`、`web/src/pages/providers/*`、`web/src/pages/{account,users}/*`、`web/src/pages/auth/*`、`web/src/pages/applications/tabs/UiCustomizationTab.tsx`、`web/src/shared/ui/ProviderFields/*`、`web/src/shared/lib/branding.ts`（待建）（新增）。

主要动作：Provider 按“注册表 → 委托 → 删除重复 → 清理前端”四步走；资料同步抽出字段策略与共享表单；登录注册与定制页统一品牌投影与交互规范。

验收标准：见 [重构设计方案](blueprint.md) 第 6、7、8 节的判据；三项各自需要端到端用例，不能只用单测替代。

测试与覆盖率策略：Provider 覆盖四类创建/编辑/测试连接/删除；资料同步覆盖自助与管理面双路径一致性；登录注册覆盖键盘操作、错误态、移动端视口与定制预览一致性。

提交计划：`refactor(providers): drive provider forms from field registry`、`refactor(providers): delegate dedicated endpoints to unified service`、`refactor(users): share profile policy between self and admin paths`、`feat(web): unify application branding pipeline`。

风险与依赖：Provider 改造期间存在双写校验窗口，需保留回退开关与差异日志；资料同步涉及既有 API 语义（PATCH/PUT），不得改变对外行为；品牌统一会影响大量快照测试，需同批更新快照并人工核对。

## 6. 阶段五：测试与 CI

范围：把覆盖率提升到目标线，补齐接口集成覆盖，产出可视化报告，强化失败阻断。

涉及文件：`.github/workflows/ci.yml`、`web/vitest.config.ts`、`web/package.json`、`scripts/`（新增覆盖率汇总脚本）、各域 `*_test.go`、`web/src/**/*.test.tsx`、`docs/testing/*`。

主要动作：后端把 Coverage gate 从 38 提升到 60，并按域拆分阈值避免“总量达标、关键域裸奔”；前端接入 coverage provider 并设 60 阈值；新增 operation 级接口覆盖统计（以 `openapi.yaml` 的 780 个 operation 为分母，统计有路由级测试证据的比例），目标 80%；CI 上传 HTML 覆盖率与测试摘要作为构建产物；测试失败即阻断合并。

验收标准：后端总覆盖率 ≥ 60% 且核心域（`auth`、`users`、`providers`、`applications`）不低于总阈值；接口 operation 覆盖 ≥ 80%；前端覆盖率 ≥ 60%；CI 产出可视化报告可下载；失败即红。

测试与覆盖率策略：优先补关键路径与拒绝路径，不为凑数写断言空洞的测试；数据库相关用例使用隔离库并串行；前端以行为测试为主，避免快照替代断言。

提交计划：`test(backend): raise coverage to 60 percent with domain gates`、`test(web): add vitest coverage thresholds`、`ci: publish coverage artifacts and block on failure`。

风险与依赖：接口覆盖率统计需要把 operation 与实际测试建立映射，初期以“有路由级测试文件的模块”为代理指标，逐步细化到 operation；数据库用例依赖隔离库环境。

## 7. 阶段六：四大安全审计

范围：代码安全、信息安全、功能安全、数据安全四份独立子报告与整改。

涉及文件：`docs/` 下安全审计报告（按文档治理新增受控文档）、`tests/security/gosec-scan.sh`、`.gosecrc.json`、`contracts/registries/{permissions,tenant-isolation,security-readiness}.yaml`、`internal/platform/{crypto,ssrf,scopeauthorizer}`、`docs/architecture/{security-architecture,threat-model}.md`。

主要动作：按 [重构设计方案](blueprint.md) 第 9 节基线逐项取证；高危与中危必须修复，低危形成处理记录与风险评估；引用现有门禁（凭据脱敏、RLS 策略内容、权限键、错误写出）作为机器证据；对无法取得 L6 的项目明确写“未验证”。

验收标准：高危 0、中危 0 或全部有批准的风险接受记录；四份报告各自有范围、方法、发现、证据、结论、整改项；OPEN 项状态调整必须有证据支撑，不得为降低数量关闭。

测试与覆盖率策略：安全用例覆盖越权、租户穿越、凭据泄漏、会话撤销、注入与 SSRF 拒绝路径；自动化扫描与人工审计结论分开表述。

提交计划：`security(audit): add code security findings and remediation`、`security(audit): add information security review`、`security(audit): add functional safety and data lifecycle review`。

风险与依赖：真实外部渠道与生产类配置不可用，相关结论只能到 L5；支付、短信、IdP 的凭据不得写入仓库。

## 8. 阶段七：四维自检与验收报告

范围：文档完整性、代码规范、测试通过率、功能一致性四维自检，输出成果清单与验收报告。

涉及文件：`docs/release/acceptance-report.md`、`docs/release/delivery-validation-report.md`、`docs/testing/test-report.md`、`docs/design/refactor/*`（状态与版本更新）、`CHANGELOG.md`。

主要动作：逐项核对交付物状态、校验结果与关联关系；把四维自检结果写入验收报告，明确“通过 / 有条件通过 / 不通过 / 待验收”；列出遗留风险与未验证边界；更新文档状态与版本表。

验收标准：四维各有可重跑命令与结果；交付清单与仓库实际文件一一对应；未验证项显式列出；验收结论不把自动化通过等同于真实环境验收。

测试与覆盖率策略：复用前六阶段的报告与产物，不重复跑全量门禁；对关键项做一次抽检复跑以证明结果可复现。

提交计划：`docs(release): add four-dimension self-check and acceptance report`、`docs(changelog): record refactor programme completion`。

风险与依赖：验收结论依赖前六阶段是否真实完成；若数据库与浏览器环境仍不可用，结论只能是“有条件通过”。

## 9. 阶段依赖与阻塞矩阵

| 阶段 | 依赖 | 当前阻塞 | 解除条件 |
|---|---|---|---|
| 文档体系 | 无 | `.trae` 证据缺失 | 证据迁入仓库或改引当前锚点 |
| 数据库与持久层 | 文档基线 | 无 PostgreSQL/Docker | 提供隔离库 DSN |
| 全量重构 | 持久层试点通过 | 无 | 试点仓储改造合入 |
| 专项优化 | 统一写入路径 | 无 | 阶段三错误码与类型改造完成 |
| 测试与 CI | 重构后结构稳定 | 前端锁文件损坏（D1） | 修正 `web/pnpm-lock.yaml` 并固定 pnpm 版本 |
| 安全审计 | 实现稳定 | 外部渠道凭据缺失 | 按渠道提供沙箱凭据 |
| 四维自检 | 前六阶段 | 同上 | — |

## 10. 度量口径

覆盖率以 `go tool cover -func` 总语句覆盖率与分域覆盖率为准，前端以 vitest coverage 报告为准；接口覆盖率以 `openapi/openapi.yaml` 的 operation 数为分母，以有路由级测试证据的 operation 数为分子，映射关系单独登记并随路由变更同步；文档完整性以 `check_sdlc_docs.py` 与 `check-doc-links.py` 为准；功能一致性以专项优化的端到端用例结果为准。任何指标都不得用调整阈值的方式达成。
