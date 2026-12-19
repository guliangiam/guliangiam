---
doc_id: GL-IAM-ADR-044
title: 租户品牌定制：净化、作用域、CSP 与对比度
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream: []
downstream: []
related: [contracts/schema/10_tenant.yaml, contracts/schema/20_identity.yaml, web/src/shared/lib/dom-purify.ts, web/src/shared/hooks/useBrandedDocument.ts, web/src/shared/ui/SigninItemStyle.tsx, web/src/features/theme/OrganizationThemeProvider.tsx, web/src/app/theme/contrast.ts, internal/transport/http/middleware/security_headers.go, contracts/registries/open-items.yaml, docs/design/refactor/blueprint.md]
classification: internal
---

# ADR-044：租户品牌定制：净化、作用域、CSP 与对比度

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-20 | 架构负责人 | 固定品牌 HTML/CSS/令牌的净化边界、租户作用域、CSP 强制与对比度目标 | 待评审 |

**决策状态：Target/Open**——客户端已具备标签/属性/取值白名单、CSSOM 重建与组织 token 白名单等基础，但统一 Branding 描述符、服务端规范化、CSP 强制、租户 CSS 对比度约束与应用级主色仍未完成；`OPEN-FE-11` 与品牌上传资产矩阵保持开放。

## 背景

租户可配置品牌 Logo、favicon、标题、自定义页头、自定义 CSS 与主题令牌，这些内容会进入匿名登录/注册页和管理台。品牌数据由租户管理员写入，渲染上下文却可能是其他用户甚至未登录访客，形成典型的存储型 XSS/CSS 注入面：`</style><script>` 能逃出样式元素，CSS 转义能重建被过滤的 `url()`，自定义页头的 `<link>` 或 `meta http-equiv` 能改变文档行为。

同时，品牌定制必须限定在租户/应用范围内，不能影响其他租户、管理台或全局主题；视觉可用性也不能只靠“看起来没问题”，需要可计算的对比度门槛。

## 决策

1. **品牌是一个受控描述符**：应用/组织品牌配置统一投影为 `Branding` 描述符（Logo、favicon、标题、页头、CSS、令牌、登录项样式）；登录、注册、定制预览与管理台只消费描述符，不各自解析原始列。
2. **HTML 净化按上下文分层**：
   - 正文 HTML 走 DOMPurify 的标签/属性白名单，禁止 `script`/`style`/`iframe`/表单元素与事件属性；
   - 文档页头只接受 `meta`/`link`，`link` 仅允许 `stylesheet`/`preload`/`modulepreload` 且 URL 必须为 `http(s)`/协议相对；`meta http-equiv` 仅允许 `content-type`/`x-ua-compatible`；控制字符直接丢弃该属性；
   - 净化使用惰性模板解析并逐节点重建，未登记标签/属性不带到真实 DOM。
3. **CSS 只重建、不透传**：解析到隔离的 constructable stylesheet，按“规则类型 + 选择器 + 属性 + 取值”白名单重建；属性为 allow-list，值中出现 `url(`/`expression(`/`javascript:`/`vbscript:`/`-moz-binding` 即丢弃；未知 at-rule 整体丢弃。无 CSSOM 时使用加固正则回退，仍剥离 HTML 逃逸字符与 CSS 转义。
4. **租户作用域**：登录项 CSS 的选择器统一加登录壳作用域（`.login-content`）；组织主题 CSS 注入带 `data-organization-theme` 标记的独立 `<style>`，切换组织时清理。`meta`/`link` 节点带标记并在卸载时移除，避免品牌泄漏回管理台或下一个应用。
5. **令牌白名单与对比度**：组织主题令牌只接受白名单键与可解析值；深浅色表面/文字令牌不跨模式直接复用，链接与错误色按 WCAG 2.1 AA 正文门槛（4.5:1）向可读方向调整，半透明前景先按落底合成再计算。
6. **CSP 作为第二道防线**：安全头中间件输出 `default-src 'self'; script-src 'self'; frame-ancestors 'none'` 等策略；Target 是强制模式并对内联样式使用 nonce/hash，而不是长期依赖 `style-src 'unsafe-inline'`。
7. **Target：服务端规范化**：品牌写入时在服务端做长度、URL scheme、HTML/CSS 结构与令牌键的规范化/拒绝，客户端净化保留为纵深防御；匿名公开投影只输出该应用所属租户的品牌字段，不因客户端提交 ID 跨租户读取。

## 理由与替代方案

- **完全信任租户 CSS/HTML**：等于把存储型 XSS 交给每个租户管理员；即使管理台有权限门槛，匿名登录页仍会执行。
- **只做前端黑名单过滤**：CSS 转义、`</style>` 逃逸与 `meta` 提升都会绕过简单替换；必须按 allow-list 重建。
- **只做服务端清洗、不保留客户端净化**：服务端渲染、导出、预览或缓存路径仍可能把原文带到浏览器；两层净化互为兜底。
- **用 iframe 隔离品牌页**：能降低 DOM 影响，但会破坏登录表单、OAuth 跳转、Cookie 与可访问性，成本高于收益。
- **直接禁用所有自定义 CSS**：安全但损失产品能力；当前选择是受控子集 + 作用域 + CSP。

## 后果

- 品牌内容可用能力受限：未登记属性、at-rule、`meta http-equiv` 与第三方脚本一律不可用；这是有意的安全取舍，产品文案需说明。
- 净化在客户端执行意味着服务端仍保存原文；数据库泄露会暴露租户配置，但不直接等于可执行脚本。Target 的服务端规范化会把拒绝前移。
- CSP 强制可能使租户 CSS 或既有内联样式失效；切换前需要报告收集与逐租户验证，回滚只能回到 report-only，不能移除净化。
- 对比度校正会改变租户选择的品牌色，必须以可解释的算法与预览呈现，避免“配置色与最终色不一致”的投诉。

## 验证证据

- 代码事实：`dom-purify.ts` 的 `sanitizeHtml`/`sanitizeHeadHtml`/`sanitizeCss`；`useBrandedDocument.ts` 的 head 注入与卸载；`SigninItemStyle.tsx` 与 `LoginShellLayout.tsx` 的作用域 CSS；`OrganizationThemeProvider.tsx` 的 token 白名单、独立 `<style>` 与对比度校正；`contrast.ts` 的 `contrastRatio`/`AA_TEXT_CONTRAST`/`lightenToContrast`；`security_headers.go` 的 CSP 默认值。
- 结构事实：`contracts/schema/20_identity.yaml` 的 `app_form_config.custom_css`/`custom_header` 等列；`contracts/schema/10_tenant.yaml` 的 `organization_theme_settings.tokens`/`custom_css` 与 `organization_branding` 布尔列。
- 前端复验：`pnpm --dir web test --run src/shared/lib/dom-purify src/shared/hooks/useBrandedDocument src/features/theme src/pages/auth`；`pnpm --dir web typecheck`。
- 安全复验：对 `sanitizeHeadHtml`/`sanitizeCss` 的负向样本覆盖 `</style><script>`、`url(javascript:)`、CSS 转义重建、非法 `meta http-equiv` 与 `data:` 链接；CSP 报告的违规样本进入部署观察，不以“header 已下发”替代违规取证。

## 开放边界

- `OPEN-FE-11`：应用级品牌主色列尚未进入声明层与公开投影，当前主色仍由组织主题或默认主题提供。
- `OPEN-API-114`：品牌图片上传、对象存储匿名读取与跨租户对象矩阵尚未闭合；品牌 URL 可达不等于对象授权正确。
- CSP 仍为 report-only，`style-src` 含 `unsafe-inline`；在强制前不得宣称存储型 XSS 已被 CSP 兜底。
- 租户 CSS 的对比度不在服务端强制，`contrast.ts` 只约束主题派生色；自定义 CSS 仍可制造低对比度文本。

## 复审条件

新增品牌字段、允许新的 HTML 标签/属性/CSS 规则、改变作用域选择器、切换 CSP 强制模式、引入服务端净化、调整对比度门槛或品牌资源存储方案时复审。任何为兼容租户 CSS 而恢复 `unsafe-inline`、跳过净化或允许 `javascript:`/`data:` 链接的改动，都属于安全默认值变更，须单独批准并附负向回归。
