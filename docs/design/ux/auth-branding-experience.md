---
doc_id: GL-IAM-DES-015
title: 登录注册与应用界面定制视觉交互规格
version: 1.3.3
status: draft
owner: 产品原型师
approver: null
baseline: e62079af
upstream:
- GL-IAM-DES-001
- GL-IAM-DES-003
- GL-IAM-DES-009
- GL-IAM-DES-011
downstream: []
related:
- docs/design/refactor/blueprint.md
- docs/design/auth/authentication.md
- docs/design/frontend/console.md
- contracts/schema/20_identity.yaml
- web/src/pages/auth/LoginShellLayout.tsx
- web/src/pages/auth/LoginSigninForm.tsx
- web/src/pages/auth/SignupFormItems.tsx
- web/src/pages/applications/tabs/UiCustomizationTab.tsx
- web/src/shared/lib/auth-signin-items.ts
- web/src/shared/lib/dom-purify.ts
classification: internal
---

# 登录注册与应用界面定制视觉交互规格

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.3.3 | 2026-12-20 | 全栈工程师 | 补 §4.8：`signinState.passwordAllowed` 与 `enableSignup` 是服务端强制而非展示投影（SSO-only/停用应用的口令登录返回 403，应用关闭注册返回 403，邀请码注册例外）；RADIUS 保留原 401 准入语义 | 待评审 |
| 1.3.2 | 2026-12-19 | 产品原型师 | 落地 §4.3 登录项编排约束：定制页在「允许口令」时把 Password 可见开关置灰并保留原值、对已关闭的 Password 配置给出「不会生效」说明，SSO-only 下保存前用 `hasUsableSigninPath` 拦截无入口配置；登录停用态文案补齐 11 种语言真译文 | 待评审 |
| 1.3.1 | 2026-12-19 | 产品原型师 | 落地 §4.5：新建 `contracts/registries/signin-methods.yaml`（11 方法 / 15 别名 / 2 个仅前端子模式）、`scripts/gen_signin_methods.py` 生成 Go+TS、`scripts/check-signin-methods.py` 四向校验并接线 verify-docs/CI/Makefile/零差异；后端单一派生 `DeriveSigninState` 输出四态投影 `signinState`，写侧规范化并拒绝未知值；前端拆分 `isPasswordBased`/`usesPasswordInput` 并消费投影；移除目标态（待建）标记 | 待评审 |
| 1.3.0 | 2026-12-19 | 产品原型师 | 按 Q-AUTH-07 裁决新增 §4.5：登录方式闭集落独立注册表（camelCase 规范键 + `legacy_aliases`、读写规范化、未知值 fail-close）、显式 `password_based`/`local_credential` 双属性、四态判定与组织/应用合成、前端派生拆分、生成器与门禁、五条必测；同步 §12.4 与判据；目标态注册表与生成/校验脚本按（待建）标注，避免写成既有路径 | 待评审 |
| 1.2.0 | 2026-12-19 | 产品原型师 | 按架构裁决改写 §4.4：SSO-only 由 `app_signin_config` 派生（空数组允许密码、显式非空不含 Password 才 SSO-only、异常 fail-close）、跳过项与保留项清单、按会话所属应用判定自助改密、三条必测用例；新增 §12.4 治理建议与 UXA18/UXA19 | 待评审 |
| 1.1.0 | 2026-12-19 | 产品原型师 | 补充实现级基线：令牌实值与精确尺寸、`formOffset` 四档对齐、八个 `FormSection` 名称与字段边界、逐项可访问性清单、Password 强制可见与 SSO-only 例外 | 待评审 |
| 1.0.1 | 2026-12-19 | 文档工程师 | front matter `upstream` 补 DES-001 设计导航，闭合双向追溯；无正文语义变更 | 待评审 |
| 1.0.0 | 2026-12-19 | 产品原型师 | 建立登录、注册与定制页的视觉令牌、布局模式、状态矩阵、可访问性与品牌投影契约建议 | 待评审 |
| 1.1.0 | 2026-12-19 | 产品原型师 | 补充实现级基线：令牌实值与精确尺寸、`formOffset` 四档对齐、八个 `FormSection` 名称与字段边界、逐项可访问性清单、Password 强制可见与 SSO-only 例外 | 待评审 |
| 1.2.0 | 2026-12-19 | 产品原型师 | 按架构裁决改写 §4.4：SSO-only 由 `app_signin_config` 派生（空数组允许密码、显式非空不含 Password 才 SSO-only、异常 fail-close）、跳过项与保留项清单、按会话所属应用判定自助改密、三条必测用例；新增 §12.4 治理建议与 UXA18/UXA19 | 待评审 |
| 1.3.0 | 2026-12-19 | 产品原型师 | 按 Q-AUTH-07 裁决新增 §4.5：登录方式闭集落独立注册表（camelCase 规范键 + `legacy_aliases`、读写规范化、未知值 fail-close）、显式 `password_based`/`local_credential` 双属性、四态判定与组织/应用合成、前端派生拆分、生成器与门禁、五条必测；同步 §12.4 与判据 | 待评审 |

设计锚点：[DESIGN:ux/auth-branding-experience]

## 1. 目标与范围

### 1.1 目标

登录页、注册页与应用界面定制页三者共用一套品牌投影与一套渲染组件：定制页预览即真实页面，登录与注册在任何视口下视觉与交互一致，定制能力不成为安全缺口。

三条不可交换的约束：

1. 品牌配置只经一次解析生成 `Branding` 描述符，页面内不直接读应用配置字段。
2. 定制页预览复用登录/注册的真实渲染组件，不另写预览 DOM。
3. 租户可控的 HTML/CSS 注入必须经过净化并限定作用域，安全默认不因视觉可配置而放宽。

### 1.2 范围内

视觉令牌与布局规范、登录/注册页面结构、定制页信息架构、状态矩阵、错误与加载规范、响应式断点、可访问性、Casdoor 借鉴边界、品牌投影与接口契约建议、验收标准。

### 1.3 范围外

认证协议流程（OAuth2/OIDC/SAML/CAS）、MFA 与 Passkey 的交互细节、验证码服务商接入、多语言文案翻译本身。上述内容分别由 DES-003、DES-004 与 i18n 治理承载。

## 2. 设计依据

| 事实 | 来源 | 对本规格的约束 |
|---|---|---|
| 登录壳消费 `formCss`、`formCssMobile`、`formSideHtml`、`formBackgroundUrlMobile`、`headerHtml`、`footerHtml`、`customCss` 并按优先级注入样式 | [代码事实] `web/src/pages/auth/LoginShellLayout.tsx` | 视觉可配置面固定为这组字段，新增能力须先进契约 |
| 整页 HTML（`customSigninHtml`）存在时替代整页，其余装饰不再叠加 | [代码事实] `web/src/pages/auth/LoginShellLayout.tsx` | 定制页必须显式提示被旁路的字段 |
| CSS 经 `sanitizeCss` 加 `.login-content` 作用域，HTML 经 `sanitizeHtml` 净化 | [代码事实] `web/src/shared/lib/dom-purify.ts` | 净化与作用域是硬约束，不允许为视觉效果放行 |
| 布局宽度为分栏 `min(100%, 980px)`、紧凑 `min(100%, 460px)`，栅格为侧栏 `260–360px` + 表单自适应 | [代码事实] `web/src/pages/auth/LoginShellLayout.tsx` | 视觉规范以此为基线，不引入第二套宽度体系 |
| 移动断点为 768px，表单位置由 `formOffset` 四档决定 | [代码事实] `web/src/shared/lib/auth-signin-items.ts` | 断点与位置档位是唯一枚举，不允许页面自定义 |
| 登录项有默认清单并按名称合并，应用配置只覆盖默认项 | [代码事实] `web/src/shared/lib/auth-signin-items.ts` | 登录项编排必须保留必需项，不能配出不可登录的页面 |
| 注册字段由 `SignupFormItems` 单一渲染源承载，真实页与预览共用 | [代码事实] `web/src/pages/auth/SignupFormItems.tsx` | 预览一致性由组件复用保证，不靠人工比对 |
| 定制页按品牌、基本设置、登录项、注册项、实时预览、背景、表单样式、自定义 HTML/CSS 分区 | [代码事实] `web/src/pages/applications/tabs/UiCustomizationTab.tsx` | 分区顺序作为信息架构基线，新增字段须归属既有分区 |
| 定制页提供撤销/重做与整组重置，并校验注册项名称非空且不重复 | [代码事实] `web/src/pages/applications/tabs/UiCustomizationTab.tsx` | 编辑安全网是必备能力，不可退化为直接覆盖保存 |
| 品牌投影 `branding.ts` 与令牌单点为 DES-011 §8 的已裁决方向 | [契约事实] `docs/design/refactor/blueprint.md` | 本文把裁决翻译为描述符、令牌与验收口径 |
| `app_signin_config.signin_methods` 为 `TEXT[]` 非空、默认空数组；`disable_signin` 为布尔 | [契约事实] `contracts/schema/20_identity.yaml` | SSO-only 由这两个字段派生，不新增布尔列 |
| 登录方式取值为域常量闭集，匹配去空白且大小写不敏感 | [代码事实] `internal/domain/applications/signin_methods.go` | 派生判定必须复用同一匹配语义 |

## 3. 视觉规范（实现级基线）

本节给出可直接落地的数值。取值以 `web/src/styles.css` 令牌为唯一来源[代码事实]；实现方按表取值，不得在组件内出现未登记的像素或色值。

### 3.1 令牌实值

| 令牌 | 实值 | 用途 |
|---|---|---|
| `--gl-color-primary` / `-hover` / `-active` | `#0b8073` / `#0b7a67` / `#096b5c` | 主按钮、链接、焦点环、Tabs 指示条 |
| `--gl-color-on-primary` | `#ffffff` | 实心主色底上的前景文本 |
| `--gl-color-text` / `-secondary` / `-tertiary` | `#102a2c` / `rgba(16,42,44,0.66)` / `#5f7076` | 正文、辅助文字、弱提示 |
| `--gl-color-bg` / `-bg-elevated` | `#f8fbfb` / `#ffffff` | 页面背景、卡片底 |
| `--gl-color-border` / `-strong` | `rgba(16,42,44,0.08)` / `rgba(16,42,44,0.12)` | 卡片描边、分隔线 |
| `--gl-color-error` / `-error-text` | `#cf2e2e` / `#9f2b25` | 错误描边、错误文字 |
| `--gl-color-success` / `--gl-color-warning` | `#1f9d6c` / `#c67a22` | 成功与警告徽标 |
| `--gl-panel-bg` | 亮色 `rgba(255,255,255,0.84)`，暗色 `rgba(31,31,31,0.88)` | 登录卡片底色 |
| `--gl-space-1…6` | `4 / 8 / 12 / 16 / 20 / 24` px（另含 `32 / 40 / 48`） | 间距阶梯 |
| `--gl-font-size-xs…4xl` | `12 / 13 / 14 / 16 / 20 / 22 / 26 / 28` px | 字号阶梯 |
| `--gl-font-weight-*` | `400 / 500 / 600 / 700` | 正文到标题 |
| `--gl-line-height` | `1.5` | 正文字高 |
| `--gl-radius-sm…2xl`、`-full` | `6 / 10 / 14 / 18 / 24`、`999` px | 控件圆角到卡片圆角 |
| `--gl-shadow-lg` / `--gl-card-shadow` | `0 22px 60px rgba(12,48,50,0.08)` | 登录卡片投影 |
| `--gl-transition-fast/normal/slow` | `150ms / 250ms / 350ms ease` | 交互过渡 |

约束：颜色与尺寸的 JS 镜像由 `scripts/gen_brand_palette.py` 生成并由 `scripts/check-token-parity.py` 校验，禁止在组件里复制第二份色值表。

### 3.2 布局数值

| 项目 | 桌面（≥769px） | 移动（≤768px） | 说明 |
|---|---|---|---|
| 外层内边距 | `24px` | `var(--gl-space-3)` = `12px` | 登录壳根容器 |
| 卡片宽度（紧凑） | `min(100%, 460px)` | `min(100%, 460px)` | `formOffset` 为 1/2/3 |
| 卡片宽度（分栏） | `min(100%, 980px)` | 回落紧凑宽度 | `formOffset=4` |
| 卡片内边距 | `24px`（Card 默认） | `var(--gl-space-4)` = `16px` | 移动端压缩 |
| 分栏栅格 | `minmax(260px, 360px) minmax(0, 1fr)` | `minmax(0, 1fr)` | 移动端收起侧栏 |
| 栅格间距 | `24px` | `var(--gl-space-4)` = `16px` | 侧栏与表单之间 |
| 分区纵向间距 | `20px` | `20px` | 壳内 `Space` 尺寸 |
| 卡片圆角 | `var(--gl-radius-2xl)` = `24px` | `24px` | `.gl-panel` |
| 卡片描边 | `1px solid color-mix(in srgb, var(--gl-color-primary) 14%, var(--gl-shell-border))` | 同左 | 主色微染描边 |
| 卡片背景 | `var(--gl-panel-bg)` | 同左 | 半透明玻璃 |
| 卡片投影 | `var(--gl-shadow-lg), inset 0 1px 0 rgb(255 255 255 / 6%)` | 同左 | 单层外投影 + 顶部高光 |
| 背景模糊 | `backdrop-filter: blur(12px)` | 同左 | 与半透明底配合 |

媒体查询基线：桌面装饰样式包裹在 `@media (min-width: 769px)`，移动覆盖包裹在 `@media (max-width: 768px)`；两段互斥，不存在同时生效区间[代码事实]。

### 3.3 排版与控件数值

| 元素 | 数值 | 说明 |
|---|---|---|
| 表单标题 `h1` | `26px` / `700` / 行高 `1.3` / 字距 `-0.025em` / `text-wrap: balance` | 长标题允许换行，不截断 |
| 表单副标题 `p` | `14px` / `--gl-color-text-secondary` / 行高 `1.6` / `text-wrap: pretty` | 缺省不渲染 |
| 标题区 | `gap: 8px`，`margin-bottom: 4px` | 标题与副标题之间 |
| 字段纵向间距 | `18px` | `.login-form .ant-form-item` |
| 输入控件 | 最小高度 `40px`，圆角 `var(--gl-radius-md)` = `10px` | 含前后缀输入框 |
| 主按钮 | 最小高度 `40px`，字重 `600`，投影 `0 12px 26px color-mix(primary 24%, transparent)` | 加载中保持宽度 |
| 登录方式 Tabs | `padding-block: 10px`，指示条高 `3px`、圆角 `999px` | 移动端可横向滚动 |
| 复选框 | 圆角 `6px`；聚焦 `outline: 2px solid primary; outline-offset: 2px` | 键盘可见焦点 |
| 品牌 Logo | `max-width: 160px`，`max-height: 40px`（移动 `32px`），`object-fit: contain` | `alt` 取应用显示名 |
| 辅助文字 | `12px`（`--gl-font-size-xs`） | 提示、计数、状态 |
| 全局焦点环 | `2px` 主色，偏移 `2px` | 与复选框规则一致 |

### 3.4 `formOffset` 四档对齐

| 取值 | 容器对齐（主轴/交叉轴） | 模式 | 结构 |
|---|---|---|---|
| `1` | `flex-start` / `flex-start` | 紧凑 | 表单贴顶部左侧 |
| `2`（默认） | `center` / `center` | 紧凑 | 表单居中 |
| `3` | `center` / `flex-end` | 紧凑 | 表单贴底部居中 |
| `4` | `center` / `stretch` | 分栏 | 卡片撑满高度，左侧品牌栏 + 右侧表单 |

规则：取值必须是 `1|2|3|4` 的字符串或数字，缺省与非法值一律回落 `2`；`4` 是唯一的分栏判定依据，不允许用其他字段推导分栏[代码事实]。

规则：新增视觉值必须先落到令牌；`formCss` 等租户样式只允许覆盖 `.login-content` 作用域内的选择器与令牌，不允许改写全局类名。

## 4. 登录页

### 4.1 三种布局模式

| 模式 | 触发 | 结构 | 说明 |
|---|---|---|---|
| 居中紧凑 | `formOffset` 为 1/2/3 | 单卡片，宽度 `min(100%, 460px)` | 表单位置按档位靠上/居中/靠下 |
| 左右分栏 | `formOffset=4` | 卡片宽度 `min(100%, 980px)`，左侧品牌侧栏 + 右侧表单 | 侧栏可放 `formSideHtml` |
| 整页自定义 | `customSigninHtml` 非空 | 替代整页 | 其余装饰字段不生效，必须提示 |

### 4.2 线框（分栏）

```text
┌──────────────────────────────────────────────────────────────┐
│                       [品牌 Logo]                            │
│  ┌──────────────────────────┬────────────────────────────┐  │
│  │ 应用名                   │  登录                      │  │
│  │ 描述文字                 │  [语言切换]                │  │
│  │ 侧栏 HTML                │  用户名  [____________]    │  │
│  │                          │  密码    [____________] 👁 │  │
│  │                          │  [ ] 记住我   忘记密码？   │  │
│  │                          │  [        登录        ]    │  │
│  │                          │  ── 或使用以下方式 ──      │  │
│  │                          │  [G] [W] [企业微信]        │  │
│  │                          │  还没有账号？立即注册      │  │
│  └──────────────────────────┴────────────────────────────┘  │
│                        [页脚 HTML]                           │
└──────────────────────────────────────────────────────────────┘
```

### 4.3 登录项编排约束

默认项清单为 Logo、语言、登录方式、用户名、密码、验证码、协议、人机验证、登录按钮、忘记密码、注册链接、第三方提供商。规则：

1. 用户名、登录按钮为必需项，配置为不可见时按默认可见处理，并在定制页给出说明；`Password` 按 §4.4 的强制可见与 SSO-only 例外处理。
2. 登录方式与用户名/密码同时关闭时页面不可登录，定制页保存前拦截并提示。
3. 第三方提供商区块为空时不渲染分隔线与空容器。
4. 语言切换项在组织仅有一种语言时不渲染。

### 4.4 Password 强制可见与 SSO-only 例外

裁决：`Password` 项默认强制可见；是否允许密码登录由**应用级** `app_signin_config` 派生，不新增布尔字段。仅当该应用被判定为 SSO-only 且至少存在一个可用外部登录方式时，允许隐藏。

判定来源（单一派生，不新增字段）：

```text
允许密码 = !disable_signin && (signin_methods 为空数组 || 含 "Password")
```

| `disable_signin` | `signin_methods` | 判定 | 说明 |
|---|---|---|---|
| `false` | 空数组 `{}` | 允许密码 | 未配置等同存量行为，不视为异常 |
| `false` | `["Password", …]` 或 `["password", …]` | 允许密码 | 大小写与首尾空白不敏感，与现有匹配语义一致[代码事实] |
| `false` | 显式非空且不含 Password（如 `["OIDC"]`） | SSO-only | 只有显式非空才可能进入 SSO-only |
| `true` | 任意 | 不允许密码 | 属「禁止登录」终态，登录页展示停用提示，不与 SSO-only 共用同一文案 |
| 任意 | 解析异常（类型不符、读取失败） | 允许密码 | fail-close：异常一律按允许密码处理，**但空数组不属异常** |

判定顺序（命中即停止）：

1. `disable_signin=true` → 不允许密码，页面进入停用态。
2. `signin_methods` 为空数组 → 允许密码，`Password` 强制可见。
3. 含 Password（大小写不敏感）→ 允许密码，`Password` 强制可见。
4. 显式非空且不含 Password → SSO-only：存在可用外部登录方式时可隐藏 `Password`，无可用外部方式时按可见处理并拦截保存。
5. 读取或解析异常 → 允许密码（fail-close）。

SSO-only 生效后跳过与口令生命周期绑定的强制项，但安全基线不降级：

| 类别 | SSO-only 下 | 依据 |
|---|---|---|
| 首次登录强制改密 | 跳过 | 无本地口令可改，强制改密会成为死路 |
| 密码过期策略 | 跳过 | 无口令有效期可言 |
| 密码强度提示与规则展示 | 跳过 | 不出现口令表单即不展示规则 |
| 凭据存在性校验 | 保留 | 外部身份仍需解析到唯一本地凭据与用户 |
| MFA / 二次验证 | 保留 | 外部登录不豁免第二因素 |
| 会话与令牌策略（有效期、单点登出、并发会话） | 保留 | 与登录渠道无关 |

判定范围：自助改密必须按**会话所属应用**判定，不得只看组织。会话缺失应用上下文时（如管理后台会话）按允许密码处理；应用配置读取失败同样按允许密码处理（fail-close）。

连带影响（来自现有登录方式判定语义[代码事实]）：`Password` 不可见时，口令、LDAP、WebAuthn 三个 Tab 全部禁用，必须由外部登录方式承接。

| 场景 | Password 开关 | Signin methods | 保存校验 | 登录页表现 |
|---|---|---|---|---|
| 允许密码（空数组或含 Password） | 禁用（强制可见） | 可配 | 通过 | 展示口令 Tab 与密码字段 |
| SSO-only 且有外部提供商 | 可关闭 | 可配 | 通过 | 隐藏密码字段与口令类 Tab，仅展示外部登录 |
| SSO-only 且无外部提供商 | 禁用（强制可见） | 可配 | 拦截并提示「SSO-only 需至少一个可用外部登录方式」 | 不发布该配置 |
| 读取或解析异常 | 禁用（强制可见） | 可配 | 通过 | 保守展示口令登录 |
| `disable_signin=true` | 不适用 | 不适用 | 通过 | 停用态提示，不渲染登录表单 |

配套要求：

1. 关闭 `Password` 时，定制页在登录项分区展示阻断式说明，列出被连带禁用的 Tab。
2. 保存前统一校验「至少一种可用登录方式」，覆盖 `Password`、验证码登录、外部提供商三类来源。
3. 隐藏 `Password` 属于安全默认变更，必须写入审计并记录操作者与应用。
4. 登录页在 SSO-only 下不渲染空的口令表单容器，避免出现无字段的空白卡片。
5. 实现注记：现有 `PasswordLoginEnabled()` 对空数组返回 `false`[代码事实] `internal/domain/applications/signin_methods.go`，与本文的空数组语义不一致；落地时改为单一派生函数（空数组视为允许），并补空数组单测，避免在多个调用点各自判断。
6. 本节只定义「是否允许口令」；四态判定、注册表字段与门禁见 §4.5，两处必须同源，不允许各自推导。

测试用例（三条必测，缺一不算通过）：

| 用例 | 输入 | 期望 |
|---|---|---|
| 空数组允许 | `disable_signin=false`，`signin_methods=[]` | 允许密码；`Password` 项强制可见；不跳过强制改密与密码过期 |
| 含密码允许 | `disable_signin=false`，`signin_methods=["password","oidc"]` | 允许密码；口令与 OIDC 同时可用；不跳过强制改密与密码过期 |
| 显式 SSO-only | `disable_signin=false`，`signin_methods=["oidc"]` | SSO-only：允许隐藏 `Password`；跳过硬改密与密码过期；**MFA 仍强制**；无外部方式时保存被拦截 |

补充用例：`disable_signin=true` 任意 `signin_methods` 进入停用态；`signin_methods` 类型异常时回落允许密码。

### 4.5 登录方式注册表与四态判定

闭集不放进 Schema：PostgreSQL 数组 `CHECK` 与 MySQL 方言无法同源，语义一旦写进 DDL 就会在方言间漂移。登录方式闭集由独立注册表承载，Schema 只保留 `TEXT[]` 存储与列注释。

注册表位置：`contracts/registries/signin-methods.yaml`。结构约定（键名为规范键，全部显式声明，不允许缺省继承）：

```yaml
version: 1
methods:
  - key: password
    password_based: true
    local_credential: true
    legacy_aliases: [Password, password]
    label_i18n: auth:signin.methodTabs.password
  - key: ldap
    password_based: true
    local_credential: false
    legacy_aliases: [LDAP]
    label_i18n: auth:signin.methodTabs.ldap
```

规范键与判定属性（`legacy_aliases` 取种子与历史数据中已出现的展示值[代码事实] `db/seeds/V1__guliangiam_seed_init.sql`）：

| 规范键 | `password_based` | `local_credential` | `legacy_aliases` | 说明 |
|---|---|---|---|---|
| `password` | 是 | 是 | `Password`、`password` | 本地口令 |
| `ldap` | 是 | 否 | `LDAP` | 目录口令绑定，口令在外部目录 |
| `verificationCode` | 否 | 否 | `Verification code` | 短信/邮件验证码 |
| `webauthn` | 否 | 是 | `WebAuthn` | 本地公钥凭据，不使用口令 |
| `faceId` | 否 | 是 | `Face ID` | 本地生物特征凭据 |
| `deviceLogin` | 否 | 否 | `Device login` | 设备码轮询 |
| `wechat` | 否 | 否 | `wechat`、`WeChat` | 第三方社交登录 |
| `dingtalk` | 否 | 否 | `DingTalk` | 第三方社交登录 |
| `lark` | 否 | 否 | `Lark` | 第三方社交登录 |
| `cas` | 否 | 否 | `CAS` | 协议联合登录 |
| `qrcode` | 否 | 否 | `QR code` | 扫码登录入口，对应前端 Tab 键 |

两个属性各管一件事，不得互相替代：

- `password_based` 只用于判定是否允许口令登录与是否 SSO-only。
- `local_credential` 只用于判定本地凭据是否存在，进而决定 MFA 是否必须强制、本地改密与口令过期是否适用。

读写约束：

1. 规范键统一使用前端 camelCase，便于 TS 联合类型直接消费。
2. 读侧统一经 mapper 规范化：去首尾空白、大小写折叠、别名查表；映射结果必须是规范键。
3. 未知值 fail-close：读侧遇到既非规范键也无别名映射的值，按「口令不可用且需人工核对」处理并记录告警，不静默忽略、不猜测相似键。
4. 写侧只写规范键，写入前校验成员资格，未知值拒绝并返回字段级错误。

四态判定（优先级从上到下，命中即停）：

| 状态 | 派生条件 | 口令表单 | 强制改密/口令过期 | MFA |
|---|---|---|---|---|
| `disabled` | 组织级或应用级 `disable_signin=true` | 不渲染，页面进入停用态 | 不适用 | 不适用 |
| `unconfigured` | 未禁用，且 `signin_methods` 为空数组 | 渲染，等同允许口令（存量行为） | 适用 | 按常规策略 |
| `sso_only` | 未禁用，非空，且无任何 `password_based=true` 方法 | 不渲染口令容器 | 跳过 | 必须强制（无本地凭据来源） |
| `mixed` | 未禁用，非空，且至少一个 `password_based=true` 方法 | 渲染 | 仅当存在 `local_credential=true` 方法时适用 | 按常规策略 |

组织级与应用级合成规则：

1. `disable_signin` 取更严格者：任一层为 `true` 即 `disabled`。
2. 状态判定以应用级 `signin_methods` 为准；组织级只提供禁用与默认值。
3. 停用态必须标注来源（组织 / 应用 / 两者同时），便于排障。
4. `disable_signin` 打开时登录项选择器置灰但**保留原值**，关闭后恢复，不自动清空配置。
5. 轮换序列：`disabled` 优先于 `unconfigured`，`unconfigured` 优先于 `sso_only`，`sso_only` 优先于 `mixed`；不允许出现同时命中两个状态。

前端派生修正：

| 现状 | 问题 | 修正 |
|---|---|---|
| `isPasswordMethod()` 将 `password`、`ldap`、`webauthn` 一并视作口令[代码事实] `web/src/shared/lib/auth-signin-items.ts` | `webauthn` 不使用口令，误判会让 SSO-only 与 MFA 判定同时偏离 | 拆为两个派生：`isPasswordBased(key)` 读注册表 `password_based`，`usesPasswordInput(key)` 仅覆盖 `password`/`ldap` 的输入形态；MFA 判定读 `local_credential` |
| 组件内出现方法名字面量 | 新增方法需要改多处 | 一律读生成物（TS 联合类型 + 属性表），禁止硬编码方法清单 |

生成物与门禁（缺一不算收口）：

| 门禁 | 职责 |
|---|---|
| `scripts/gen_signin_methods.py` | 由注册表生成 Go 常量与 TS 联合类型；`--check` 参与零差异门禁 |
| `scripts/check-signin-methods.py` | 校验每个方法显式声明两个布尔、前端 Tab 键为规范键子集、别名与 mapper 双向覆盖无悬空、种子中的取值可全部映射、生成物零差异 |
| OpenAPI | `signinMethods` 描述写明闭集来源、空数组语义与大小写/别名兼容 |
| `scripts/check-registry-sync.py` | 把新注册表纳入消费方登记，避免注册表存在但无人校验 |

测试矩阵（五条必测）：

| 用例 | 输入 | 期望 |
|---|---|---|
| 空数组允许 | `disable_signin=false`，`signin_methods=[]` | 状态 `unconfigured`；口令可用；强制改密与过期适用 |
| 含口令允许 | `["password","oidc"]` | 状态 `mixed`；口令与 OIDC 同时可用；强制改密适用 |
| 显式 SSO-only | `["oidc"]` | 状态 `sso_only`；口令不可用；跳过硬改密与过期；**MFA 仍强制** |
| 停用态 | `disable_signin=true`，任意非空 | 状态 `disabled`；不渲染口令表单；选择器置灰且原值保留 |
| 未知值 fail-close | `["Passwrod"]`（拼写错误） | 不映射为 `password`；按口令不可用处理并告警；写入侧直接拒绝 |

### 4.6 错误与提示

| 场景 | 呈现位置 | 规范 |
|---|---|---|
| 字段校验失败 | 字段下方 | 红字 + 红框，回车提交后聚焦首个错误 |
| 凭据错误 | 表单顶部 | 错误条，说明「用户名或密码不正确」，不区分账号是否存在 |
| 账号锁定/待验证 | 表单顶部 | 错误条 + 明确下一步动作（等待解锁、去验证、联系管理员） |
| 限流 | 表单顶部 | 提示剩余等待时间，提交按钮进入冷却 |
| 协议告警（OAuth/SAML/CAS 上下文） | 卡片上方 | 信息条，说明当前登录发起方与应用 |
| 组织列表加载失败 | 登录方式区块 | 警告条 + 重试，不阻断用户名密码登录 |
| 第三方登录失败 | 表单顶部 | 错误条 + 重试，回到登录页不丢失已填用户名 |
| 网络失败 | 表单顶部 | 错误条 + 重试按钮，保留输入 |

错误文案统一为「发生了什么 + 可以做什么」，不展示内部错误码与堆栈。

### 4.7 加载态

| 阶段 | 呈现 |
|---|---|
| 应用配置加载 | 卡片骨架，保留页头品牌位 |
| 登录项与提供商加载 | 表单可见，登录方式区块占位骨架 |
| 提交中 | 按钮 loading + 表单只读，禁用重复提交 |
| 第三方跳转前 | 按钮 loading + 「正在跳转」 |
| 验证码发送中 | 按钮倒计时禁用，展示剩余秒数 |

### 4.8 服务端强制点（E2E F2/F3）

`app-login` 返回的 `signinState` 与 `passwordAllowed` 是投影，不是安全边界。登录/注册入口必须按同一裁决再判一次：

1. **口令登录**（`POST /api/v1/auth/login`，含 `applicationId` 或组织默认应用）：`DeriveSigninState(organization.disableSignin, application.disableSignin, application.signinMethods)` 为 `disabled` / `sso_only` / 未知方法 fail-close 时拒绝口令路径；`disabled` 与 `sso_only` 统一返回 403 `forbidden`，不泄露账号是否存在。
2. **RADIUS 登录**保留独立准入（原有 401 语义），不套用浏览器登录的 403，避免协议侧行为回归。
3. **注册**（`POST /api/v1/auth/signup`）：组织 `disableSignup` 与应用 `enableSignup=false` 取严；邀请码属于管理员发起的注册，两级开关都不拦截。
4. 判据：同一应用的 `app-login.passwordAllowed=false` 与口令登录被拒绝必须一致；E2E 覆盖 SSO-only 口令登录、应用关闭注册两个用例。

## 5. 注册页

### 5.1 结构

注册页与登录页共用壳与卡片，字段由注册项配置驱动，控件类型支持输入、密码、下拉、多行文本与隐藏。

### 5.2 字段与校验

| 字段 | 控件 | 校验要点 | 提示规范 |
|---|---|---|---|
| 用户名 | 文本 | 长度、字符集、同组织唯一 | 就地提示可用性，避免提交后才报错 |
| 邮箱/手机 | 文本 + 发码按钮 | 格式、验证码、冷却 | 未填收件人时发码按钮禁用并说明原因 |
| 密码 | 密码 | 强度分级、最小长度、与用户名不同 | 强度条 + 文字分级，不只靠颜色 |
| 确认密码 | 密码 | 与密码一致 | 失焦即校验 |
| 验证码 | 文本 + 发码 | 一次性、有效期、错误次数 | 过期提示重新发送 |
| 协议 | 复选框 + 弹窗 | 必须勾选 | 未勾选提交时就地高亮并说明条款位置 |
| 人机验证 | 组件 | 由组织已启用的验证码提供商渲染 | 未配置提供商时不渲染控件 |

### 5.3 注册页专属状态

| 状态 | 呈现 |
|---|---|
| 注册未开放 | 说明页 + 返回登录，不渲染空表单 |
| 邀请注册 | 顶部展示邀请来源与目标组织，隐藏组织选择 |
| 发码冷却 | 按钮显示剩余秒数，禁止重复发送 |
| 协议未勾选 | 提交拦截 + 复选框高亮 + 滚动到协议行 |
| 字段重复 | 对应字段标红，提示「已存在」并给登录链接 |
| 成功 | 成功态卡片 + 下一步（直接登录或等待审核），不自动跳回登录页导致用户困惑 |

## 6. 应用界面定制页

### 6.1 信息架构

八个 `FormSection` 是定制页的唯一分区单位，顺序、名称与字段归属固定如下。名称取自 i18n 键的简体中文值[代码事实]，实现时按左侧键取值，不得写死中文。

| # | FormSection 名称（i18n 键） | 字段边界 | 校验与约束 | 对预览的影响 |
|---|---|---|---|---|
| 1 | 应用品牌（`application.brandSection`） | Logo、图标（favicon）、页面标题 | 图片地址协议白名单与尺寸上限；标题长度上限 | 全帧：页头品牌位、标签页标题 |
| 2 | 基本设置（`application.basicSettings`） | `formOffset` 四档 | 取值必须为 `1\|2\|3\|4`，非法回落 `2` | 全帧：卡片宽度、对齐、是否分栏 |
| 3 | 登录项（`application.signinItems`） | 登录项编排：顺序、可见性、自定义项 | 必需项约束；`Password` 按 §4.4；至少一种可用登录方式 | 登录帧：字段与按钮的出现顺序 |
| 4 | 注册项（`application.signupItemsSection`） | 注册项编排：名称、控件类型、必填、可见、顺序 | 名称非空且不重复；控件类型闭集；至少保留一个可提交字段 | 注册帧：字段列表与校验提示 |
| 5 | 实时预览（`application.previewLive`） | 无持久化字段；仅承载双帧、桌面/移动切换、全屏 | 不写入配置，不参与保存与撤销栈的持久化 | 不适用（自身即预览） |
| 6 | 背景图片（`application.backgroundImages`） | 桌面背景 `formBackgroundUrl`、移动背景 `formBackgroundUrlMobile` | 绝对地址；禁止引号、括号、空白等可截断 `url()` 的字符 | 全帧：外层背景与遮罩 |
| 7 | 登录表单样式（`application.loginFormStyling`） | 桌面 CSS `formCss`、移动 CSS `formCssMobile`、侧栏 HTML `formSideHtml` | 经 `sanitizeCss` 加 `.login-content` 作用域；侧栏 HTML 经净化 | 全帧：样式覆盖与分栏侧栏内容 |
| 8 | 自定义 HTML 与 CSS（`application.customHtmlCss`） | 页眉 `headerHtml`、页脚 `footerHtml`、登录整页 `signinHtml`、注册整页 `signupHtml`、全局 CSS `customCss`、自定义 head | 净化白名单；整页 HTML 与装饰字段互斥并提示旁路范围 | 全帧：整页替代或页眉页脚叠加 |

边界规则：

1. 字段只归属一个分区，禁止在两个分区同时编辑同一字段。
2. 影响品牌资产（Logo、图标、标题）归 1；影响布局（位置、宽度、分栏）归 2；影响「有哪些字段/项」归 3、4；影响「长什么样」归 6、7、8；预览无配置。
3. 新增可定制字段必须先确定归属分区，再补 i18n 键与帮助文案，不得新增第九个分区。
4. 分区之间不共享状态；撤销/重做以整组配置为单位，不按分区独立回滚。
5. 分区标题下必须有单行说明该分区影响范围，帮助文案与字段同源（`help/descriptions.json`）。

### 6.2 定制页线框

```text
┌──────────────────────────────────────────────────────────────┐
│ 应用详情 / 界面定制     [撤销][重做][重置 ▾]     提示文本     │
├───────────────────────────────┬──────────────────────────────┤
│ 品牌 / 基本设置 / 登录项      │  实时预览                    │
│ 注册项 / 背景 / 表单样式      │  ┌─────────┬─────────┐       │
│ 自定义 HTML-CSS               │  │ 登录预览│ 注册预览│       │
│                               │  │[桌面|移动]│[桌面|移动]│   │
│                               │  └─────────┴─────────┘       │
└───────────────────────────────┴──────────────────────────────┘
```

### 6.3 预览一致性

1. 预览帧调用与真实页相同的壳与字段组件，仅替换数据来源为表单当前值。
2. 预览支持桌面/移动断点切换；移动预览同时收起分栏，避免侧栏挤压表单。
3. 预览中的字段只读但可聚焦，密码框不回显真实值。
4. 预览不发起真实认证请求，不触发验证码发送与第三方跳转。
5. 整页 HTML 生效时，预览展示该 HTML 并可一键切换到「装饰模式」查看被旁路内容。

### 6.4 编辑安全网

| 能力 | 规则 |
|---|---|
| 撤销/重做 | 覆盖全部定制字段，提交后清空历史 |
| 恢复已保存 | 二次确认，回到上次保存值 |
| 恢复默认值 | 二次确认，说明将清空全部定制项 |
| 未保存离开 | 拦截导航并提示，提供继续编辑/放弃 |
| 代码字段 | 提供模板与清空；非空时载入模板需二次确认 |
| 保存前校验 | 注册项名称非空且不重复、URL 格式、CSS/HTML 不阻断但提示风险 |

## 7. 状态矩阵

### 7.1 页面级

| 状态 | 登录 | 注册 | 定制页 |
|---|---|---|---|
| 加载 | 卡片骨架 | 卡片骨架 | 分区骨架 + 预览占位 |
| 就绪 | 渲染登录项 | 渲染注册项 | 渲染全部分区与预览 |
| 配置缺失 | 回落默认品牌与默认登录项 | 回落默认注册项 | 以默认值初始化表单 |
| 配置加载失败 | 默认品牌 + 不阻断登录 | 默认注册项 + 可重试 | 错误结果页 + 重试 |
| 无权限 | — | — | 403 结果页 |
| 整页 HTML | 替代整页 | 替代整页 | 分区内提示生效范围 |

### 7.2 组件级

| 组件 | 状态 | 规范 |
|---|---|---|
| 输入框 | 默认/聚焦/错误/禁用/只读 | 焦点环可见，错误态同时改边框与文字颜色 |
| 密码框 | 隐藏/显示 | 眼睛按钮可键盘操作，`aria-pressed` 表达状态 |
| 主按钮 | 默认/悬停/按下/加载/禁用 | 加载中保持宽度不跳动 |
| 复选框 | 未选/已选/错误/禁用 | 错误态在标签与控件同时标识 |
| 第三方按钮 | 默认/悬停/加载 | 加载时展示品牌图标转圈，文案改为「正在跳转」 |
| 验证码组件 | 加载/就绪/失败/过期 | 过期可点击刷新，失败给文字说明 |

### 7.3 反馈时序

| 动作 | 反馈时限要求 | 呈现 |
|---|---|---|
| 点击提交 | 立即 | 按钮 loading，字段锁定 |
| 提交成功 | 立即 | 成功提示或页面跳转 |
| 提交失败 | 立即 | 顶部错误条，保留输入 |
| 验证码发送 | 立即 | 倒计时开始 + 成功提示 |
| 预览切换断点 | 立即 | 帧内布局切换，不重载整页 |

## 8. 可访问性逐项清单

每项均为可判定的实现要求，验收时逐条勾选；「验证」列给出最小检查方式。

| 编号 | 范围 | 要求 | 验证 |
|---|---|---|---|
| A11Y-AUTH-01 | 页面结构 | 登录/注册页有且仅有一个 `<main>` 与一个 `<form>`；标题层级从 `h1` 开始不跳级 | DOM 断言 |
| A11Y-AUTH-02 | 标签关联 | 每个输入通过 `label for`/`id` 或 `aria-labelledby` 关联标签，占位符不作为唯一标签 | 检查器 + 读屏 |
| A11Y-AUTH-03 | 语言 | 根节点 `lang` 随当前语言切换更新；整页自定义 HTML 场景下由外壳补 `lang` | 切换语言后读 DOM |
| A11Y-AUTH-04 | 焦点顺序 | 顺序为品牌 → 语言 → 登录方式 → 用户名 → 密码 → 附加项 → 主按钮 → 忘记密码 → 注册链接；`tabindex` 不出现正值 | 键盘逐次 Tab |
| A11Y-AUTH-05 | 焦点可见 | 所有可聚焦元素具备 `2px` 主色焦点环、偏移 `2px`，无 `outline: none` 无替代 | 视觉检查 |
| A11Y-AUTH-06 | 键盘可达 | 回车提交与按钮提交等价；第三方登录、语言切换、密码可见性、验证码刷新均可仅用键盘触发 | 键盘全流程 |
| A11Y-AUTH-07 | 错误播报 | 表单级错误容器 `role="alert"`；字段错误 `aria-invalid="true"` + `aria-describedby` 指向错误文本 | 读屏 + DOM 断言 |
| A11Y-AUTH-08 | 错误聚焦 | 提交失败后焦点移动到首个错误字段，且不因重渲染丢失 | 手工 + 单测 |
| A11Y-AUTH-09 | 加载状态 | 提交中按钮 `aria-busy="true"` 且保持宽度；骨架容器 `aria-hidden="true"` 避免朗读占位文本 | DOM 断言 |
| A11Y-AUTH-10 | 密码可见性 | 眼睛按钮具 `aria-label`（显示/隐藏密码）与 `aria-pressed`，切换不移动焦点 | 手工 + 单测 |
| A11Y-AUTH-11 | 第三方按钮 | 可读名称包含提供商名（如图标 + 文字），不依赖图标传达语义；图标 `aria-hidden="true"` | DOM 断言 |
| A11Y-AUTH-12 | 对比度 | 正文、按钮文字、错误文字与背景对比度满足 WCAG AA；品牌色不达标时自动派生可读前景 | 对比度工具 |
| A11Y-AUTH-13 | 动效 | 遵循 `prefers-reduced-motion: reduce`，关闭非必要过渡与位移动画 | 系统偏好切换 |
| A11Y-AUTH-14 | 文字放大 | 200% 缩放与 320px 等效宽度下无内容截断、无横向滚动、按钮文案不被裁切 | 缩放回归 |
| A11Y-AUTH-15 | 状态播报 | 验证码倒计时、发送成功、登录方式切换通过 `aria-live="polite"` 播报，不打断输入 | 读屏 |
| A11Y-AUTH-16 | 定制页预览 | 预览帧为可聚焦区域并提供说明性 `aria-label`；预览内交互元素不进入主文档 Tab 序列 | 键盘 + DOM 断言 |

## 9. 响应式

| 视口 | 登录 | 注册 | 定制页 |
|---|---|---|---|
| ≥1280px | 分栏或居中，卡片最大宽度按模式 | 同登录 | 左编辑右预览并排 |
| 1024–1279px | 分栏侧栏收窄，表单最小宽度保持 | 同登录 | 编辑与预览上下堆叠，预览可全屏 |
| 768–1023px | 单卡片居中，侧栏隐藏 | 单卡片 | 分区单列，预览在分区内 |
| <768px | 单列，卡片内边距 16px，主按钮全宽 | 单列，主按钮全宽 | 分区单列，预览帧高度自适应，工具栏吸顶 |

移动端附加规则：页眉页脚使用绝对定位时需为内容预留安全间距，避免遮挡表单；背景图优先使用移动专用图，缺失时回落到桌面图并加遮罩保证文本可读。

## 10. 品牌投影

### 10.1 描述符

```ts
type Branding = {
  app: { name: string; displayName: string; description?: string };
  media: { logoUrl?: string; faviconUrl?: string; backgroundUrl?: string; backgroundUrlMobile?: string };
  theme: { primary?: string; tokens: Record<string, string> };
  layout: { formOffset: 1 | 2 | 3 | 4; split: boolean };
  chrome: { headerHtml?: string; footerHtml?: string; sideHtml?: string };
  style: { customCss?: string; formCss?: string; formCssMobile?: string };
  items: { signin: SigninItem[]; signup: SignupItem[] };
  override?: { fullPageSignin?: string; fullPageSignup?: string };
};
```

约束：

1. 描述符由唯一函数从应用配置解析，登录、注册、预览三处只接受描述符。
2. 描述符解析包含净化与作用域处理，消费方不再各自调用净化函数。
3. 描述符不包含任何密钥或未脱敏字段。

### 10.2 令牌映射

`theme.tokens` 由品牌主色派生（主色、悬停、按下、前景、焦点环、选中背景），派生算法保证对比度；页面通过 `ConfigProvider` 与 CSS 变量同时注入，禁止页面内写死色值。

## 11. Casdoor 借鉴边界

| 借鉴点 | 采纳方式 |
|---|---|
| 应用级品牌配置驱动登录页 | 沿用「应用即品牌单元」的模型，字段以本项目 `applications` 与表单配置为准 |
| 登录项可编排 | 沿用数组式编排与默认项合并，必需项不可关闭 |
| 内置实时预览 | 沿用「预览即真实组件」的做法，双帧并排 + 断点切换 |
| 独立的品牌与样式分区 | 沿用分区组织，字段命名与控件保持本项目规范 |

| 不借鉴点 | 约束 |
|---|---|
| 单文件巨型页面与按类型堆叠分支 | 页面按 Controller/View 拆分，表单由配置驱动 |
| `any` 与类型断言绕过 | 描述符与配置字段强类型，禁止 `as any` |
| 预览另写一套 DOM | 预览必须复用真实组件 |
| 无净化直接注入 HTML/CSS | 一律经净化与作用域限定 |

## 12. 接口契约建议

### 12.1 公开配置投影

登录/注册页需要一份免登录可读的应用配置投影，建议：

- `GET /api/v1/applications/{id}/login-config`（按组织与客户端标识解析）返回 `Branding` 所需的字段子集，不返回任何密钥、回调白名单细节与内部策略。
- 响应携带 `ETag`，客户端以 `If-None-Match` 复用缓存，减少登录页首屏等待。
- 响应头 `Cache-Control` 由服务端决定，包含用户上下文的响应禁止公共缓存。

### 12.2 定制写入

- `PATCH /api/v1/applications/{id}` 字段级补丁，定制字段集中在 UI 配置对象内。
- 保存前服务端重做注册项名称唯一性、登录项必需项与整页 HTML 冲突校验，返回字段级错误。
- 建议返回 `{ revision, warnings[] }`，把「整页 HTML 将旁路某字段」这类非阻断提示交由前端呈现，而不是静默丢弃。

### 12.3 安全边界

| 项 | 约束 |
|---|---|
| CSS | 白名单属性与函数，禁用 `expression`、外部 `@import`、越界选择器；统一加壳作用域 |
| HTML | 白名单标签与属性，禁用脚本、事件属性、内联 `javascript:`；图片与外链协议白名单 |
| 背景图 URL | 仅允许绝对地址且不含引号、括号、空白等可截断 `url()` 的字符 |
| 整页 HTML | 与装饰字段互斥，保存时返回冲突提示；生效时记录审计 |
| 预览 | 预览帧使用沙箱化容器，不继承页面会话能力 |

### 12.4 登录方式派生与治理（已裁决）

密码允许判定复用 `app_signin_config`，不新增布尔字段；闭集不进 Schema，落独立注册表。已裁决口径：

| 项 | 裁决 | 目的 |
|---|---|---|
| 闭集承载 | 独立注册表 `contracts/registries/signin-methods.yaml`；PG 数组 `CHECK` 与 MySQL 无法同源，故不写入 DDL | 方言间不漂移 |
| 规范键 | 前端 camelCase（`password`、`verificationCode`、`webauthn`…），`legacy_aliases` 兼容种子中的 `Password`、`WebAuthn`、`LDAP` 等展示值 | 单一写入口径，读侧兼容存量 |
| 读写规范 | 读侧 mapper 规范化（去空白、大小写折叠、别名查表），未知值 fail-close 并告警；写侧只写规范键，未知值拒绝 | 防止拼写漂移误判状态 |
| 必备属性 | 每个方法显式声明 `password_based` 与 `local_credential`；SSO-only 只看前者，MFA 只看后者 | 两个判断互不代偿 |
| Schema 注释 | `signin_methods` 列注释写明空数组语义与别名兼容 | 语义随结构声明流传 |
| 生成器 | `scripts/gen_signin_methods.py`生成 Go 常量与 TS 联合类型，接入零差异门禁 | 前后端同源 |
| 校验门禁 | `scripts/check-signin-methods.py`校验字段显式、前端 Tab 键为规范键子集、别名与 mapper 双向覆盖、种子取值可映射、生成物零差异；`check-registry-sync.py` 纳入消费方 | 注册表有主 |
| OpenAPI | `signinMethods` 描述补闭集来源、空数组语义与别名/大小写兼容 | 契约与实现一致 |
| 派生入口 | 后端单一派生函数输出四态，前端只消费投影中的状态，不重复实现 | 判定不分叉 |
| 状态表达 | `disabled`、`unconfigured`、`sso_only`、`mixed` 四态分离，禁用与仅外部登录不共用文案 | 处理路径不同 |

明确不做：新增 `passwordLoginEnabled` 之类的布尔列或组织级开关；以组织维度覆盖应用维度；把空数组当作「显式禁用」；在 Schema 里写数组成员 `CHECK`。

## 13. 验收标准

下表编号为设计验收判据，用于本规格的评审与回归勾选，不复用 `docs/acceptance-criteria.md` 的契约 AC 编号；正式 AC 需由产品与测试负责人在验收条件文档中单独登记。

| 编号 | 判据 | 验证方式 |
|---|---|---|
| UXA01 | 登录、注册与定制预览消费同一 `Branding` 描述符，页面不直接读取应用配置字段 | 代码审查 + 类型约束 |
| UXA02 | 定制预览与真实登录页在同一配置下视觉一致 | 截图对比（1440/390） |
| UXA03 | 必需登录项被关闭时按默认可见处理，页面始终可登录 | 组件测试 |
| UXA04 | 注册项名称重复或为空时保存被拦截并定位字段 | 组件测试 |
| UXA05 | 整页 HTML 生效时展示旁路字段清单，不静默丢弃 | 组件测试 |
| UXA06 | 错误态覆盖字段级、表单级与协议级三类，文案含下一步动作 | 手工用例 + 文案清单 |
| UXA07 | 加载态不引起布局跳动，按钮加载保持宽度 | 视觉回归 |
| UXA08 | 键盘可完成登录与注册全流程，错误可被读屏播报 | a11y 用例 |
| UXA09 | 390px 与 1440px 无横向滚动，页眉页脚不遮挡表单 | 视口回归 |
| UXA10 | 租户 CSS 不逸出登录壳，`portal` 与文档其余部分样式不受影响 | 注入用例 |
| UXA11 | 恶意 HTML/CSS 载荷被净化，脚本与事件属性不执行 | 安全用例 |
| UXA12 | 定制页撤销/重做/重置在提交后状态正确 | 组件测试 |
| UXA13 | 实现取值与 §3 的令牌实值和尺寸表逐项一致，组件内无未登记像素与色值 | 代码审查 + 视觉回归 |
| UXA14 | `formOffset` 四档对齐符合 §3.4，非法值回落 `2`，仅 `4` 触发分栏 | 组件测试 |
| UXA15 | 定制页恰有八个 `FormSection`，名称取自登记 i18n 键，字段归属无跨区重复 | 组件测试 + i18n 门禁 |
| UXA16 | 密码允许判定按 §4.4 的派生式执行：空数组与含 Password 允许，显式非空不含 Password 为 SSO-only，`disable_signin=true` 为停用态，解析异常回落允许 | 策略矩阵用例（三条必测） |
| UXA17 | §8 的十六条可访问性要求逐条可验证通过 | a11y 用例 + 手工清单 |
| UXA18 | SSO-only 下跳过硬改密与密码过期但保留 MFA、凭据存在性与会话/令牌策略 | 集成用例 |
| UXA19 | 自助改密按会话所属应用判定，不因组织级配置误放行或误拦截 | 集成用例（跨应用会话） |
| UXA20 | 四态判定与合成符合 §4.5：`disabled` 优先、空数组为 `unconfigured`、显式非空无口令方法为 `sso_only`、含口令方法为 `mixed`；停用态标注来源且选择器置灰保原值 | 策略矩阵用例 |
| UXA21 | 注册表与生成物同源：Go 常量与 TS 联合类型由 `gen_signin_methods.py` 生成且零差异，`check-signin-methods.py` 覆盖显式字段、Tab 键子集、别名与 mapper、种子取值 | 生成器与门禁 |

## 14. 待确认项

| 编号 | 问题 | 责任角色 | 阻塞原因 | 关闭条件 |
|---|---|---|---|---|
| Q-AUTH-01 | 是否引入独立 `branding.ts` 并把净化移入投影层 | 前端技术负责人 | 影响现有调用点与快照测试 | 确认落位与迁移批次 |
| Q-AUTH-02 | 公开配置投影端点是否新增，或复用既有应用读取接口裁剪 | 架构负责人 | 涉及免登录面权限与缓存策略 | 确定端点和缓存头 |
| Q-AUTH-03 | 品牌主色派生算法的最小对比度阈值 | 设计负责人 | 影响可读性验收 | 给出阈值与派生规则 |
| Q-AUTH-04 | 整页 HTML 与装饰字段互斥时，是否允许强制覆盖保存 | 安全负责人 | 涉及审计与误配置风险 | 明确是否放行及审计要求 |
| Q-AUTH-05 | 第三方登录按钮的品牌图标是否需要灰度与深色模式变体 | 设计负责人 | 依赖各提供商品牌规范 | 给出图标资产规范 |
| Q-AUTH-06 | 移动端页眉页脚使用绝对定位时的安全间距基准值 | 设计负责人 | 影响小屏可用性 | 给出间距基准与上限 |

已裁决项：

1. Q-AUTH-07 已裁决：登录方式闭集落独立注册表 `contracts/registries/signin-methods.yaml`，不写入 Schema 的数组成员约束；规范键用 camelCase，`legacy_aliases` 兼容存量展示值；读写两侧分别规范化与拒绝未知值；每个方法显式声明 `password_based` 与 `local_credential`（§4.5、§12.4）。
2. SSO-only 判定以 `app_signin_config` 派生（§4.4），不新增 `passwordLoginEnabled` 等布尔字段；空数组视为未配置并允许密码。
3. 组织级与应用级 `disable_signin` 取更严格者，四态命名与优先级见 §4.5。
