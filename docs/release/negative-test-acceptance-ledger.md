---
doc_id: GL-IAM-REL-005
title: 上线验收台账：六类身份安全负向测试与 AC 映射、证据要求和签署位
version: 1.0.0
status: draft
owner: 测试负责人、安全负责人（文档工程师代笔）
approver: null
baseline: b1d9942
upstream:
- GL-IAM-SEC-005
- GL-IAM-SEC-006
- GL-IAM-SEC-007
- GL-IAM-REQ-005
downstream: []
related:
- docs/acceptance-criteria.md
- docs/security/README.md
- docs/security/binding-lifecycle-security-spec.md
- docs/security/revocation-propagation-matrix.md
- docs/security/compliance-claims-baseline.md
- docs/release/acceptance-report.md
- docs/release/delivery-validation-report.md
- docs/testing/test-report.md
- docs/requirements/functional.md
- contracts/registries/open-items.yaml
- artifacts/04-security-review.md
classification: internal
---

# 上线验收台账：六类身份安全负向测试与 AC 映射、证据要求和签署位

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-24 | 测试负责人、安全负责人（文档工程师代笔） | 建立 NEG-01～06 六类身份安全负向测试与既有 AC 的映射、Given/When/Then 要点、证据等级与归档要求、责任人签署位；全部条目为待验证目标验收，不预填执行结果，approver 与签署位留空 | 待评审 |

## 1. 台账性质与使用规则

1. 本台账是 [验收条件](../acceptance-criteria.md)（GL-IAM-REQ-005）在高校统一身份认证场景下的负向测试索引与证据/签署容器，不是测试报告。沿用验收条件开篇口径：**验收规格不等于执行通过**；在取得对应版本、隔离环境、命令、退出码与证据记录前，NEG-01～06 的状态一律为“待验证”，不得把代码存在、历史测试名称或文档静态核对写成运行通过。
2. 本台账不新增 AC 编号、不改变既有 AC 文本；映射全部指向 `docs/acceptance-criteria.md` 中已登记的 AC。若执行中发现缺少可承载的 AC，应先走需求/AC 变更与追溯生成流程，不得在台账中自创编号。
3. 证据等级沿用 [安全审计导航](../security/README.md) 第 3 节 L1–L6：L1 静态阅读、L2 契约/注册表、L3 自动化门禁、L4 单元/集成测试、L5 真实环境联调、L6 生产类环境与外部渠道验证。低等级证据不得外推为高等级结论。
4. 所有自动化测试必须使用新建隔离库：PostgreSQL 18 隔离库通过 `POSTGRES_TEST_DSN` 指向，多包共享同一 DSN 时以 `-p=1` 串行；执行前用 `SELECT current_database()` 核对库名，禁止连接共享开发库执行清表或迁移。MySQL 路径使用独立隔离库与显式 `organization_id` 谓词（MySQL 无 RLS）。
5. 外部系统（EduNexus/教务/人事、企业微信、真实 SCIM 厂商、RP 应用）沙箱不可用时，对应条目保持“待外部验证”，写明阻塞原因、依赖方与可复验步骤，不得为减少开放项数量而标记通过或关闭（AGENTS 不变量 9）；需要登记 `contracts/registries/open-items.yaml` 条目的，另走注册表变更，本台账不直接修改开放项状态。
6. 签署必须由责任人本人或其明确授权的流程完成；文档工程师代笔不得预填姓名、结论、签字或日期。`approver` 在文档保持 `draft` 期间为 `null`。

## 2. 六类负向测试与验收条件总映射

| 编号 | 负向测试 | 攻击/故障模型摘要 | 主映射 AC（既有） | 关联需求/开放项 | 证据层级目标 | 台账初始状态 |
|---|---|---|---|---|---|---|
| NEG-01 | 冒用学号/工号绑定他人账号 | 攻击者以自己会话尝试在请求体、回调或 state 中指定他人用户/学号/工号，诱导绑定到他人账号 | `AC-USER-002`、`AC-COV-005`、`AC-TENANT-001`、`AC-TENANT-002`、`AC-RLS-001`、`AC-RLS-002` | USER-006/007/009/011；`OPEN-API-15`（同类漏洞修复先例，已关闭） | L4 必测；学号权威侧 L5/L6 | 待验证 |
| NEG-02 | 重复绑定、并发回调与重放 | 同主体重复绑定、同一票据/授权码/幂等键重放、并发回调与并发提交 | `AC-USER-002`、`AC-IDEM-002`、`AC-IDEM-003`、`AC-OAUTH-001` | USER-006；OAuth 授权码一次性 | L4 必测（隔离库并发） | 待验证 |
| NEG-03 | 成员离职后登录与访问 | 离职/SCIM DELETE/组成员移除后，旧会话、refresh、access 与外部渠道仍可访问 | `AC-USER-001`、`AC-SESSION-001`、`AC-SESSION-004`、`AC-RISK-002`、`AC-PROTO-006`、`AC-COV-013` | JML/ADR-030；`OPEN-API-105`（单流程有限证据） | L4 本地链路；L6 外部沙箱 | 待验证（外部链路待沙箱） |
| NEG-04 | 毕业身份仍访问教师业务 | 学生毕业/附属关系变更后，其会话、令牌、角色组与教务/教师业务授权未撤销 | `AC-TENANT-001`、`AC-TENANT-002`、`AC-REBAC-002` | 无逐号直接 AC；业务 ABAC/数据范围属外部 EduNexus/教务系统 | L6 外部端到端；IAM 侧 L4/L5 | 待验证（依赖外部沙箱） |
| NEG-05 | 停用后旧会话与旧令牌仍有效 | 管理员停用/禁用后，旧 Cookie、access、refresh family、授权码、remember-me 仍有效；SID 级联传播缺口 | `AC-RISK-002`、`AC-SESSION-001`、`AC-SESSION-002`、`AC-SESSION-004`、`AC-TOKEN-006`、`AC-TOKEN-016`、`AC-PDX-010`、`AC-AUTH-009` | `RISK-012`；S-13（[安全评审](../../artifacts/04-security-review.md)，疑似待动态验证）；`OPEN-API-105/106` | L4/L5 必测；S-13 四步探针 | 待验证（S-13 未动态闭环） |
| NEG-06 | SCIM 冲突导致重复建号/重复身份 | 重复请求、相同 externalId/`(provider,subject)`、并发同步、下游冲突与死信 | `AC-PROTO-002`、`AC-PROTO-006`、`AC-COV-013`、`AC-COV-015`、`AC-DATA-005` | AUTH-072；ADR-030；`OPEN-API-106` | L4 必测；真实厂商 L5 | 待验证 |

## 3. 逐项验收台账

### 3.1 NEG-01 冒用学号/工号绑定他人账号

**Given** 攻击者拥有自己的有效会话与一个外部身份（含可篡改的绑定请求体、回调参数与 state）；目标受害用户已存在，学号/工号属于校方权威数据；组织启用外部身份 Provider 与绑定流程。

**When** 攻击者：①在绑定发起/确认请求体中加入他人 `userId`、`organizationId`、学号或工号；②篡改 OAuth 回调 state/nonce 关联到他人票据；③重放 confirm/exchange；④尝试跨租户路径与资源 ID。

**Then（通过判据）**：

- 绑定目标主体只取自服务端可信会话与 `tenantctx`，请求中的他人标识被忽略或返回确定性 400/403/404，不产生任何指向受害用户的 `user_identities` 行；
- 回调 state/nonce/PKCE/会话主体不一致时拒绝，票据不被消费（或按原子消费语义记录一次失败尝试）；
- 跨租户身份子资源返回 404，响应不泄露他租户账号、邮箱或主体存在性；跨主体尝试写安全审计；
- 扫码/确认类流程沿用 `AC-COV-005`：请求体不得绑定既有用户、confirm 同主体、exchange 一次性、并发至多一个成功。

**映射与验证入口**：`AC-USER-002`（`go test ./internal/app/users -run "Identity|Credential" -count=1`）、`AC-COV-005`（扫码会话状态机测试）、`AC-TENANT-001/002`、`AC-RLS-001/002`。绑定端点为下一迭代目标规格时（见 [GL-IAM-SEC-005](../security/binding-lifecycle-security-spec.md) 第 3、6 节），本项自动化用例随端点实施落地；实施前以同类路径（扫码绑定、管理员身份子资源）回归并保留缺口记录。

**证据要求**：请求/响应摘录（脱敏）、数据库前后镜像查询、审计记录 ID、隔离库名与 `current_database()`、测试命令与退出码、提交 SHA；学号权威侧（EduNexus/教务）的冒用样本联调为 L6 证据。

**状态**：待验证。

### 3.2 NEG-02 重复绑定、并发回调与票据重放

**Given** 同一外部身份 `(identity_type, provider_id, subject)` 已存在绑定；攻击者或网络重试持有有效票据、授权码与幂等键；存在并发回调与重复点击条件。

**When**：①对同一外部身份再次发起绑定；②用同一票据/授权码/state 重放回调；③并发提交多个 confirm/exchange；④同键异体幂等请求；⑤并发刷新同一 refresh family。

**Then（通过判据）**：

- 重复绑定返回确定性 409 且不新增身份行（`AC-USER-002`）；`(provider_id,subject)` 唯一约束为最终权威；
- 票据与授权码原子单次消费，重放返回 `invalid_grant`/冲突错误，重复兑换按 OAuth 契约撤销关联令牌（`AC-OAUTH-001`）；
- 并发确认恰好一次副作用，至多一条有效绑定（`AC-IDEM-003`、`AC-COV-005`）；同键异体返回 409（`AC-IDEM-002`）；
- 并发刷新不产生“最后写入获胜”的 family 状态损坏，合法一次重试与真正重用按测试固定的宽限语义区分。

**证据要求**：并发测试的 goroutine/线程模型、成功/失败计数、数据库唯一约束冲突记录、幂等键与票据状态流转、审计与 Outbox 记录；PG 与 MySQL 双方言分别归档（MySQL 无部分唯一索引时的等价方案须有真实库证据）。

**状态**：待验证。

### 3.3 NEG-03 成员离职后登录与访问

**Given** 一名成员同时拥有本地会话、refresh/access 令牌、外部身份（企业微信/IdP）、SCIM 账号与组成员关系；校方权威系统发起离职（SCIM DELETE/PATCH、JML 事件或管理员停用）。

**When**：①SCIM 入站处理离职；②JML 编排执行停用、组成员移除、会话/令牌撤销与出站通知；③离职成员尝试原会话访问、refresh 换新、重新登录、通过企业微信/SSO 登录；④外部协作/RP 应用接收 Back-Channel Logout/SSF 事件。

**Then（通过判据）**：

- 本地用户进入停用/撤销状态，旧会话与适用 refresh/access 在 [GL-IAM-SEC-006](../security/revocation-propagation-matrix.md) 注册传播上界内失效，重新登录被拒绝（`AC-USER-001`、`AC-SESSION-001`、`AC-RISK-002`）；
- SCIM 重复/乱序请求保持幂等，不产生重复主体，错误体符合 `AC-PROTO-006`；出站连接器与调和按 `AC-COV-013` 记录；
- 下游 RP 会话经 Back-Channel Logout/SSF/CAEP 传播，Outbox 重试、死信与对账可追踪；接收成功不被记录为“下游已注销”，须有回执/对账证据（`AC-SESSION-004`、DES-008 第 7 节）；
- 企业微信/EduNexus/教务侧的账号禁用、部门移除与渠道失效在外部沙箱取得 L6 证据；通知成功不得替代权限回收。

**证据要求**：SCIM 请求/响应与 `scimType`、JML 检查点记录、Outbox/SSF 消息与回执、各探针时间序列、外部系统截图/API 回执（脱敏）、对账差异与处置记录。`OPEN-API-105` 的 MySQL 单流程 401 证据可作为输入但不能替代本项全链证据。

**状态**：待验证；外部沙箱链路待环境，阻塞原因与复验步骤在执行记录中登记。

### 3.4 NEG-04 毕业身份仍访问教师业务

**Given** 一名学生在试点中被授予过教师/助教类角色或院系数据范围（或毕业生保留了教师业务访问）；教务/EduNexus 与 IAM、教师业务系统（如 LIMS/HRMS 类外部系统）存在联合登录、角色/组同步与 SCIM/令牌传播。

**When** 学籍状态变为毕业/离校（或附属关系终止）后：①使用既有 SSO 会话与令牌访问教师业务 API/页面；②尝试 refresh 与重新 SSO 登录；③检查组、角色绑定投影、ReBAC 元组与业务系统本地会话；④执行业务侧 DEPT/SELF/数据范围查询。

**Then（通过判据）**：

- IAM 侧角色/组/策略投影按权威事件撤销，会话与令牌按 NEG-05/SEC-006 矩阵传播；跨租户与跨主体访问被拒绝（`AC-TENANT-001/002`、`AC-REBAC-002` 的一致性与对象共享撤销）；
- 教师业务的功能授权与 DEPT/SELF/ABAC 数据范围由外部业务系统闭包裁剪并在该系统内验证；[代码事实] 基线仓库不存在 `/api/v1/lims/*`、`/api/v1/hrms/*` 路由（见 `scripts/dev/casbin-tenant-ccbupt.sql` 注释），因此本项不存在可独立承载的逐号 IAM AC，不得虚构 AC 编号；
- 毕业宽限期、校友角色与教育状态策略属于组织级/外部系统策略，其配置值、生效与到期由校方书面策略与外部系统证据确定，不硬编码进 IAM 核心枚举。

**证据要求**：EduNexus/教务沙箱的状态变更事件、IAM 组/角色/ReBAC 前后快照、业务系统访问探针（允许/拒绝矩阵）、SSO 与下游会话注销证据、校方策略文件版本；完整 L6 端到端报告。

**状态**：待验证；依赖 EduNexus/教务/教师业务沙箱与校方策略，属外部依赖缺口，保持开放并写明可复验步骤。

### 3.5 NEG-05 停用后旧会话与旧令牌仍有效（含 S-13 专项）

**Given** 用户同时持有浏览器会话（Cookie）、access token、refresh token（含 family 与 `sid` 声明）、授权码、remember-me 与信任设备；管理员具备停用/踢出权限；环境含至少两个应用副本、共享 PG/Redis 与内省端点（L5 场景）。

**When** 分别执行：①管理员停用/禁用用户；②单会话/批量踢出；③修改密码/管理员重置；④登出（S-13 路径）；⑤refresh family 重用注入。每个动作后立即并按递增间隔用旧凭据探针。

**Then（通过判据）**：

- 被撤会话及适用 refresh/access token 在注册传播上界内失效，refresh 不可续期，内省在传播上界内返回 `active=false`；批量操作有限速、独立授权、step-up 与审计，不误撤其他租户（`AC-RISK-002`、`AC-PDX-010`、`AC-SESSION-001/002/004`、`AC-TOKEN-006/016`、`AC-AUTH-009`）；
- 踢出当前会话与最后管理员保护符合 `AC-PDX-010`；跨租户会话 ID 返回 404/403 且无副作用；
- **S-13 专项**：按 [GL-IAM-SEC-006 第 5.2 节](../security/revocation-propagation-matrix.md) 四步完成登出后 access/refresh 探针并记录持续时长；在动态证据取得前，“按 SID 级联撤销”保持为缺口，S-13 不得标记已验证关闭；若 refresh 登出后仍可换新，按 SEC-006 第 5.3/5.5 节定级与排期建议处置并在本台账签署记录中体现。

**证据要求**：探针时间序列（决定时刻、DB 提交时刻、各探针首次失败时刻、内省翻转时刻）、会话/令牌/family 表状态、缓存版本与失效记录、Outbox/SSF/Back-Channel 记录、跨副本与 Redis 拓扑、时钟偏移；`RISK-012` 分位指标截图或导出；PG/MySQL 双方言与 `OPEN-API-105/106` 适用边界说明。

**状态**：待验证；S-13 为疑似项，须先完成隔离环境动态复验。

### 3.6 NEG-06 SCIM 冲突重复建号与重复身份

**Given** SCIM 入站端点与出站连接器可用；目标租户存在相同 `externalId`、相同 `(identity_type, provider_id, subject)`、软删除用户与并发同步任务；下游 SCIM 服务端可注入 409/冲突响应。

**When**：①重复提交相同 POST/PUT；②并发发送同一外部主体的创建/更新；③对软删除同名主体再次同步；④下游返回 uniqueness 冲突或死信；⑤运行定期调和（reconcile）与 LDAP/数据库同步器预览后重复执行。

**Then（通过判据）**：

- 重复请求幂等返回既有对象或确定性 409 uniqueness，不产生重复用户与重复身份（`AC-PROTO-002`、`AC-DATA-005`）；
- 入站错误体符合 `AC-PROTO-006` 的 `scimType` 映射；重复同步不产生重复主体；下游冲突进入死信与原因映射，不自动改写外部权威数据；
- 出站连接器与定期调和按 `AC-COV-013` 输出 expected-state diff 与报告；LDAP/数据库同步器重复运行不重复建号（`AC-COV-015`）；
- 并发场景满足 `AC-IDEM-003` 恰好一次副作用；MySQL 方言下显式租户谓词与唯一冲突处理有真实库证据（`OPEN-API-106` 边界）。

**证据要求**：SCIM 请求/响应序列、数据库唯一约束与行计数、死信/Outbox 记录、调和报告（含个人信息的报告按保留期与访问控制管理）、并发测试结果、真实厂商联调记录（L5）。

**状态**：待验证。

## 4. 证据等级与归档要求

1. 每条 NEG 的执行记录必须包含：台账编号与用例版本、被测提交 SHA 与工作树状态、环境层级（L1–L6）、数据库类型/版本与隔离库标识（`SELECT current_database()` 输出）、DSN 类别（脱敏，禁止记录口令）、执行命令、退出码、开始/结束时间（统一时区与 NTP 基准）、原始输出与报告路径。
2. 安全证据（请求/响应、令牌、Cookie、证件与个人信息）归档前必须脱敏；证据包访问权限按安全审计要求控制，保留期遵循 [data.md](../requirements/data.md) 第 4.1 节与 `lifecycle.yaml`；不得把含真实凭据或真实个人信息的证据提交到 Git 仓库。
3. 自动化证据优先归档于测试报告与 CI 制品；过程性排查记录写入 `.trae/documents/` 或被版本管理接纳的证据目录，不写入 `docs/` 根目录。正式测试/验收报告引用本台账编号，不复制本台账正文。
4. 失败用例必须记录：复现步骤、实际与预期差异、严重级建议、关联 OPEN/缺陷编号、修复提交与复验结果；未修复项不得在签署表中写成通过。
5. 外部沙箱证据（NEG-03/04/06 的 L5/L6 部分）须记录厂商/系统名称、版本、租户类型、沙箱有效期、对接账号权限与到期清理；外部依赖不可用期间保留“待外部验证”与可复验步骤。

## 5. 签署位

本签署表在评审会议与实际证据核验前保持空白；“结论”只允许填写：通过、有条件通过、不通过、待签署。“有条件通过”必须逐项注明关联 NEG 编号、风险接受人、到期复核日与退出条件；无证据的条目不允许签署为通过。

| 角色 | 姓名 | 结论 | 签字 | 日期 | 证据编号/备注 |
|---|---|---|---|---|---|
| 测试负责人 |  |  |  |  |  |
| 安全负责人 |  |  |  |  |  |
| 架构负责人 |  |  |  |  |  |
| 发布负责人 |  |  |  |  |  |
| DBA/SRE（隔离库、传播时延与多方言证据） |  |  |  |  |  |
| 业务/校方代表（合同或试点要求时） |  |  |  |  |  |

补充规则：

- 文档工程师仅代笔台账结构与映射，不是签署责任人；`approver` front matter 在真实签署完成并完成文档状态变更前保持 `null`。
- 发布负责人的上线批准不等于业务/校方验收签署；生产冒烟通过也不等于 NEG-03/04/06 的外部 E2E 完成。
- S-13 若经动态验证证实缺口并形成风险接受，必须在本表“证据编号/备注”列登记风险接受编号、批准人与复验到期日；未形成书面风险接受前，NEG-05 不得签署通过。

## 6. 与既有验收文档的关系

- 本台账是 [GL-IAM-REL-003 需求、安全、数据与交付验收报告](acceptance-report.md) 的细化补充：REL-003 既有的“不通过”结论、F1–F8 与 `OPEN-API-126` 等历史记录不被本台账覆盖或改写；NEG 证据可被后续验收报告版本引用。
- 交付物清单与校验结果见 [GL-IAM-REL-004 交付验证报告](delivery-validation-report.md)；测试执行记录见 [test-report.md](../testing/test-report.md) 与测试用例矩阵。
- 六类负向测试对应的安全规格分别见 [GL-IAM-SEC-005](../security/binding-lifecycle-security-spec.md) 与 [GL-IAM-SEC-006](../security/revocation-propagation-matrix.md)；合规表述与证据边界见 [GL-IAM-SEC-007](../security/compliance-claims-baseline.md)。
- 开放项状态以 [open-items.yaml](../../contracts/registries/open-items.yaml) 为唯一事实源；`OPEN-API-15` 已关闭仅作为漏洞类别与修复先例引用，`OPEN-API-105`、`OPEN-API-106` 等保持其登记状态与关闭条件。

## 7. 关联文件

- 验收条件（AC 唯一来源）：[acceptance-criteria.md](../acceptance-criteria.md)
- 安全审计导航与证据分级：[README.md](../security/README.md)
- 绑定生命周期安全规格：[binding-lifecycle-security-spec.md](../security/binding-lifecycle-security-spec.md)
- 撤权传播矩阵：[revocation-propagation-matrix.md](../security/revocation-propagation-matrix.md)
- 合规表述基线：[compliance-claims-baseline.md](../security/compliance-claims-baseline.md)
- 既有验收报告：[acceptance-report.md](acceptance-report.md)
- 交付验证报告：[delivery-validation-report.md](delivery-validation-report.md)
- 测试报告：[test-report.md](../testing/test-report.md)
- 功能需求（RISK-012、AUTH-072 等）：[functional.md](../requirements/functional.md)
- 开放项注册表：[open-items.yaml](../../contracts/registries/open-items.yaml)
- S-13 来源报告：[04-security-review.md](../../artifacts/04-security-review.md)
