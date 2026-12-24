---
doc_id: GL-IAM-DES-016
title: 提供商统一新建入口交互与视觉规格
version: 1.1.1
status: draft
owner: 产品原型师
approver: null
baseline: e62079af
upstream:
- GL-IAM-DES-001
- GL-IAM-DES-002
- GL-IAM-DES-009
- GL-IAM-DES-011
downstream: []
related:
- docs/design/refactor/blueprint.md
- docs/design/frontend/console.md
- contracts/registries/provider-kinds.yaml
- contracts/registries/permissions.yaml
- contracts/registries/errors.yaml
- scripts/check-provider-kinds.py
- web/src/pages/providers/ProvidersPage.tsx
- web/src/pages/providers/ProviderDetailPage.tsx
- web/src/pages/providers/provider-create-adapters.ts
- web/src/shared/ui/ResourceFormPage.tsx
- internal/app/providers/unified_registry.go
classification: internal
---

# 提供商统一新建入口交互与视觉规格

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.1.1 | 2026-12-24 | 文档工程师 | 按 ENG-001 版本表秩序规则将当前版本行置于首数据行；仅做表格顺序规整，不改变 §14 技术语义 | 待评审（07c 仅授权整改，非批准） |
| 1.1.0 | 2026-12-22 | 文档工程师 | 按 P0-4/ADR-046 补 §14 两级测试连接、七类结果、临时凭据、SSRF/超时/频控/审计与前端状态；不改变既有 Provider 双轨和权限边界 | 待安全/架构评审 |
| 1.0.4 | 2026-12-20 | 全栈工程师 | 补 §8.5：写入侧 `providerType` 闭集校验（闭集键/别名/驼峰变体/三方目录），未注册值返回 422 并带 `field/value/allowed`，不再静默落库为 `kind=custom`；读取历史行保持兼容 | 待评审 |
| 1.0.3 | 2026-12-19 | 文档工程师 | 字段能力注册表 `provider-fields.yaml` 已由 `a4b78f1` 落地，清除「（待建）尚无该文件」表述并改为按注册表校正文档 | 待评审 |
| 1.0.2 | 2026-12-19 | 文档工程师 | front matter `upstream` 补 DES-001 设计导航，闭合双向追溯；无正文语义变更 | 待评审 |
| 1.0.0 | 2026-12-19 | 产品原型师 | 建立身份/验证码/人脸识别/通知四类提供商共用入口、页面框架、差异化字段、状态矩阵、权限与契约建议 | 待评审 |
| 1.0.1 | 2026-12-19 | 产品原型师 | 文档 ID 由 DES-013 调整为 DES-016，避让文档审查与重签计划占用的编号；正文内容不变 | 待评审 |

设计锚点：[DESIGN:ux/provider-unified-entry]

## 1. 目标与范围

### 1.1 目标

提供商（Provider）的创建只有一条路径：`/providers/new`。身份、验证码、人脸识别、通知四类共用同一页面骨架、同一表单容器、同一保存反馈；类型差异只允许表达为「类型参数区」的字段集合差异，不允许出现第二套新建页面或按类型堆叠的条件分支表单。

判定标准只有三条：用户从任一入口进入后看到同一个页面框架；页面按类别自动推导字段组而不是复制表单；校验与错误呈现对四类完全一致。

### 1.2 范围内

- 列表页入口位置、旧新建路径重定向、深链与草稿作用域。
- 新建/编辑共用的页面框架、分区导航、字段分组与控件规范。
- 四类提供商的差异化参数矩阵与切换清理规则。
- 空态、错误态、加载态、提交态、连接测试态的状态矩阵。
- 按钮级权限、租户过滤、权限键收敛的交互口径。
- 响应式、可访问性、验收标准与后端契约建议。

### 1.3 范围外

物理表合并、后端写入实现、Schema 与迁移、密钥轮换的后端算法。上述事项以 DES-011 §6 与对应 ADR 为准，本文只约束交互与呈现。

## 2. 设计依据

| 事实 | 来源 | 对本规格的约束 |
|---|---|---|
| 列表页由统一端点聚合四个来源，行键为「来源:id」，操作按行来源分流 | [代码事实] `web/src/pages/providers/ProvidersPage.tsx` | 列表只有一张表、一套筛选；删除/编辑不得出现四个并列入口 |
| 旧新建路径重定向到统一新建页，保留 `organizationId` 并写入 `category`/`source` | [代码事实] `web/src/app/router/security-routes.tsx` | 入口唯一性由路由保证，页面不再为来源做分支 |
| 新建与编辑共用同一详情壳，分区导航固定五项且不随类型抖动 | [代码事实] `web/src/pages/providers/ProviderDetailPage.tsx` | 页面框架一次定义，类别只切换字段可见性 |
| 专用创建请求按类别分流为 captcha/notification/face-id 三种载荷 | [代码事实] `web/src/pages/providers/provider-create-adapters.ts` | 分流属于提交层实现细节，不得回显为用户可见的第二套页面 |
| `managed_via` 声明由专用子系统托管的 kind，统一端点拒绝写入并返回 422 + `meta.managedBy` | [契约事实] `contracts/registries/provider-kinds.yaml` | 托管类型在页面中必须显式提示并给出控制台跳转 |
| 四类端点分别使用 `providers:*`、`captcha-providers:*`、`face-id-providers:*`、`notification-providers:*` 权限键 | [契约事实] `internal/transport/http/api/v1/*/routes.go` | 新建入口的可见性由权限集合推导，不能只看单一键 |
| 字段能力注册表 `contracts/registries/provider-fields.yaml` 已落地，字段差异以注册表为准 | [代码事实] `contracts/registries/provider-fields.yaml` | 本文矩阵为设计基线，注册表为落地契约，两者不一致时按注册表修正文档 |
| 统一写入路径、字段注册表与适配器端口为 DES-011 §6 的已裁决方向 | [契约事实] `docs/design/refactor/blueprint.md` | 本文不重新裁决实现路径，只把裁决翻译为可执行交互 |

## 3. 入口设计

### 3.1 唯一入口与旧路径映射

所有创建动作指向 `/providers/new`，类别通过查询参数预置。

| 入口 | 目标 URL | 触发条件 | 权限 | 呈现 |
|---|---|---|---|---|
| 列表页主按钮 | `/providers/new` | 具备任一统一类别创建权限 | `providers:write` | 主按钮「新建提供商」 |
| 列表页类别下拉 | `/providers/new?category=Captcha` 等 | 具备该类别专用创建权限 | 对应专用 `*:write` | 主按钮右侧「更多创建方式」 |
| 旧验证码新建 | `/captcha-providers/new` → `/providers/new?category=Captcha&source=dedicated` | 直接访问历史链接 | 同上 | 302 式前端重定向，不渲染旧表单 |
| 旧人脸识别新建 | `/face-id-providers/new` → `/providers/new?category=FaceId&source=dedicated` | 直接访问历史链接 | 同上 | 同上 |
| 旧通知新建 | `/notification-providers/new` → `/providers/new?category=Notification&source=dedicated` | 直接访问历史链接 | 同上 | 同上 |
| 类别筛选深链 | `/providers?category=Captcha` | 列表筛选或外链 | `providers:read` 或专用 `*:read` | 预置筛选，不自动打开新建 |

规则：

1. 重定向必须保留 `organizationId`，避免平台管理员跨租户创建时丢失组织上下文。
2. `source=unified` 与 `source=dedicated` 只决定默认字段集与默认提交目标，不得改变页面布局。
3. 菜单只保留一项「提供商」。三个专用控制台入口从一级菜单移除，仅在详情页以「打开通知控制台」「打开人脸识别控制台」的语境链接出现。

### 3.2 新建入口的权限裁剪

- 具备统一类别创建权限时，主按钮直达 `/providers/new`，页面内再选类别。
- 仅具备专用类别权限时，主按钮文案改为该类别名称（例如「新建验证码提供商」）并携带 `category`，避免进入后被无权限的类别卡住。
- 既无统一权限也无任何专用权限时，不渲染创建按钮；列表页顶部展示说明性提示，指向权限申请流程，不展示禁用按钮。
- 权限加载中：按钮占位、不可点击，避免按默认值闪现后再消失。

## 4. 页面框架

### 4.1 结构

新建与编辑共用四段结构，自上而下：

1. **页头**：标题（新建时按类别取「新建身份提供商 / 新建验证码提供商 / 新建人脸识别提供商 / 新建通知提供商」，编辑时取 `displayName`）、类别徽标、状态徽标、主操作区（保存、取消、启停、测试连接、删除）。
2. **类型选择区**（仅新建第一屏）：四张类别卡片 + 每类的代表类型说明；卡片是唯一的分流控件。
3. **分区导航**：左侧锚点导航，固定七项，按类别置灰不可用项而不隐藏，避免清单长度随类型抖动。
4. **表单分区**：每区一张卡片，卡片标题下给一句话说明该区用途与安全含义。

### 4.2 线框（桌面 ≥1024px）

```text
┌──────────────────────────────────────────────────────────────┐
│ ← 提供商            新建身份提供商        [类别徽标] [状态]   │
│                                               [测试连接][保存]│
├───────────────┬──────────────────────────────────────────────┤
│ 基础信息      │ ┌ 基础信息 ────────────────────────────────┐ │
│ 连接与凭据    │ │ 组织*     名称*     显示名*    类型*     │ │
│ 类型参数      │ └──────────────────────────────────────────┘ │
│ 能力与策略    │ ┌ 连接与凭据 ──────────────────────────────┐ │
│ 用户映射      │ │ Client ID*   Client Secret(已设置 ****)  │ │
│ 认证开关      │ └──────────────────────────────────────────┘ │
│ 连接测试      │ ┌ 类型参数 ────────────────────────────────┐ │
│               │ │ 按类型渲染的字段组                       │ │
│               │ └──────────────────────────────────────────┘ │
└───────────────┴──────────────────────────────────────────────┘
```

### 4.3 线框（移动端 <768px）

分区导航折叠为顶部横向可滚动 chips，页头主操作收进「保存」主按钮 + 「更多」溢出菜单；表单统一单列，分区卡片之间保持 16px 间距。

### 4.4 分区定义

| 锚点 | 名称 | 内容 | 适用类别 | 置灰条件 |
|---|---|---|---|---|
| basic | 基础信息 | 组织、名称、显示名、类别、类型、启用开关 | 全部 | 无 |
| credentials | 连接与凭据 | Client ID / Client Secret / 证书 / Site Key / Secret Key / AccessKey / 密钥轮换 | 身份、验证码、人脸识别 | 该类型无凭据字段 |
| dynamic | 类型参数 | 回调地址、Scope、Endpoint、渠道参数、模板 ID 等 | 全部 | 该类型无扩展字段 |
| policy | 能力与策略 | 是否可登录、是否可用于 Push MFA、路由权重、限流与告警阈值 | 全部 | 该能力未在该类别开放 |
| user-mapping | 用户映射 | 字段映射表、唯一标识来源、租户归属规则 | 身份类 | 类别非身份类 |
| auth-switches | 认证开关 | PKCE、代理、签名请求、消息认证器、HTTP 头 | 身份类（SAML/OIDC/OAuth） | 类别非身份类 |
| test | 连接测试 | 测试按钮、最近一次结果、诊断详情 | 全部 | 该类型无连接探针 |

## 5. 差异化参数配置

### 5.1 字段能力注册表（契约建议）

字段差异必须来自单一数据源，前端渲染与后端校验同源。

```yaml
version: 1
families:
  - family: identity
    kinds: [oauth, oidc, saml, custom, ...]
    sections:
      - key: credentials
        fields:
          - name: clientId
            labelKey: provider.clientId
            control: text
            required: true
            secret: false
          - name: clientSecret
            labelKey: provider.clientSecret
            control: password
            required: true
            secret: true
            maskOnRead: true
      - key: dynamic
        fields:
          - name: redirectUri
            control: url
            validation: absoluteHttpsUrl
            visibleWhen: { kind: [oauth, oidc] }
  - family: captcha
    kinds: [recaptcha, recaptcha_v3, hcaptcha, turnstile, geetest, aliyun_captcha, tencent_captcha]
    sections:
      - key: credentials
        fields:
          - { name: siteKey, control: text, required: true }
          - { name: secretKey, control: password, required: true, secret: true }
      - key: dynamic
        fields:
          - { name: captchaId, control: text, visibleWhen: { kind: [geetest] } }
  - family: faceid
    kinds: [aliyun, aliyun_face_body]
    sections:
      - key: credentials
        fields:
          - { name: accessKeyId, control: text, required: true }
          - { name: accessKeySecret, control: password, required: true, secret: true }
      - key: dynamic
        fields:
          - { name: endpoint, control: text, validation: hostname }
  - family: notification
    kinds: [email, smtp, sms, wecom_app, wechat_official, webhook, custom_http]
    sections:
      - key: dynamic
        fields:
          - { name: webhookUrl, control: url, visibleWhen: { kind: [webhook, custom_http] } }
          - { name: corpId, control: text, visibleWhen: { kind: [wecom_app] } }
          - { name: smtpHost, control: text, visibleWhen: { kind: [email, smtp] } }
```

注册表是契约建议，落地位置与命名以 DES-011 §6.2 为准；本文约束其必备语义：字段分组、必填、密级、校验器、控件类型、可见条件、帮助文案键、是否只写一次。

### 5.2 四类参数矩阵

| 参数组 | 身份（OAuth/OIDC/SAML） | 验证码 | 人脸识别 | 通知 |
|---|---|---|---|---|
| 基础 | 组织、名称、显示名、类型 | 组织、名称、类型（无显示名列，见待确认） | 组织、名称、类型 | 组织、名称、投递目标、类型 |
| 连接 | Client ID、Client Secret、证书（SAML） | Site Key、Secret Key | AccessKey ID、AccessKey Secret、Endpoint | Webhook URL、Access Token、渠道凭据 |
| 类型参数 | 回调地址、Scope、授权/令牌端点、登出地址、自定义 Logo、HTTP 头 | 类型微参（如极验 captchaId） | 无 | SMTP host/port/from、企业微信 corpId/agentId、公众号 appId/templateId、短信 signName/templateCode |
| 策略 | 可登录、用户映射、租户归属、PKCE、代理、签名请求 | 是否启用、失败提示文案 | 是否启用、比对阈值 | 启用、重试次数、超时、幂等键 |
| 测试 | 真实连接探针 | 打开验证码测试弹窗，人工确认组件渲染 | 真实连接探针 | 真实连接探针（短信为只读探测，明确不发送） |

### 5.3 控件与呈现规范

| 语义 | 控件 | 规范 |
|---|---|---|
| 密文字段 | `Input.Password` + 只读掩码回显 | 编辑态显示「已设置 · `****`」，留空表示不修改；轮换走独立「轮换密钥」确认，成功后原位更新掩码 |
| 枚举类型 | `Select` + 图标 + 搜索 | 选项按类别收窄；托管 kind 不进入统一新建的可选集 |
| 布尔策略 | `Switch` + 单行解释 | 解释说明该开关影响哪条运行链路，不用「启用/禁用」这种无信息量文案 |
| URL | `Input type="url"` + 前端绝对地址校验 | 允许 http/https；SAML ACS 仅 https 时给出警告而非静默保存 |
| 长文本 | `TextArea` 自适应 | 超过 200 字符时展示字符计数 |
| 键值对 | `HttpHeaderTable` | 键重复即时标红，值中的凭据按密文控件处理 |
| 只读标识 | 文本 + 复制按钮 | 创建后的 `id`、托管 kind 的类型字段均为只读 |

### 5.4 类型切换的清理规则

1. 切换类别或类型时，保留组织、名称、显示名（身份字段不随类型变化而失效）。
2. 清空属于上一个类型的凭据与渠道字段，提交体中不得残留；清理清单由注册表推导，禁止手写第二份。
3. 切换后若已填写的密文字段被清空，必须提示「已清空 N 项凭据」，避免用户误以为沿用旧值。
4. 切换类别导致的权限不足时，保留输入并提示所需权限键，不回退到空表单。
5. 通知类别额外要求先选择投递目标（独立出站渠道 / Push MFA 提供商），两者字段集不同且不可同时填写。

### 5.5 类型专属说明位

以下说明必须常驻在对应分区顶部，不放进 hover 提示：

| 类型 | 说明要点 |
|---|---|
| 短信 | 明确「测试连接只做结构校验 / 只读鉴权探测，不发送短信」，避免把测试成功理解为送达成功 |
| 验证码 | 说明测试弹窗为人工确认渲染，不校验服务端密钥有效性 |
| 人脸识别 | 托管类型在统一页只读，凭据需在专用控制台维护，并提供跳转 |
| 通知 | 说明统一目录中的通知提供商为 Push MFA 来源，出站渠道在通知控制台维护，并提供跳转 |

## 6. 状态矩阵

### 6.1 页面级

| 状态 | 触发 | 呈现 | 可用操作 |
|---|---|---|---|
| 加载 | 详情请求或组织列表请求进行中 | 表单骨架，页头保留标题，主按钮 loading 占位 | 不可提交 |
| 就绪 | 数据到达 | 完整表单 | 全部 |
| 无权限 | 权限判定失败 | 403 结果页，说明所需权限键 | 返回列表 |
| 未找到 | 详情 404 | 404 结果页，展示被请求 id | 返回列表 |
| 加载失败 | 网络或 5xx | 错误结果页 + 重试按钮，保留面包屑 | 重试 |
| 只读 | 托管类型或策略锁定 | 表单只读 + 顶部说明条 | 跳转专用控制台、返回 |
| 草稿恢复 | 命中本地草稿 | 顶部信息条「已恢复未保存的修改」+ 丢弃 | 继续编辑、丢弃 |

### 6.2 字段级

| 状态 | 呈现 |
|---|---|
| 默认 | 标签 + 控件 + 可选帮助图标 |
| 聚焦 | 可见焦点环，命中区域不小于 32px |
| 校验失败 | 控件红色边框 + 字段下红字 + 页头错误摘要计数，提交后聚焦首个错误 |
| 禁用 | 降低对比度但保持可读，附 tooltip 说明原因（权限、托管、只写一次） |
| 只读 | 文本形态，支持复制 |
| 密文已设置 | 掩码 + 「已设置」徽标 + 轮换入口 |
| 密文待轮换 | 黄色徽标 + 到期说明 |

### 6.3 提交级

| 状态 | 呈现 | 行为 |
|---|---|---|
| 空闲 | 主按钮可点 | — |
| 校验中 | 按钮 loading，字段错误即时出现 | 阻止二次提交 |
| 提交中 | 全表单只读，按钮 loading，显示「正在保存」 | 幂等键固定，禁止重复点击 |
| 成功 | 顶部成功提示 + 跳转详情；提供「继续新建同类」 | 清空草稿 |
| 部分成功 | 主体已创建但扩展配置失败 | 黄色告警条展示 providerId 与重试入口，不跳转 |
| 失败 | 顶部错误条 + 字段级回填，保留全部输入 | 允许重试 |

### 6.4 连接测试

| 状态 | 呈现 |
|---|---|
| 未测试 | 「测试连接」按钮 + 最近一次结果为空态文案 |
| 测试中 | 按钮 loading + 进度文案，禁止重复触发 |
| 成功 | 绿色结果条 + 耗时 + 探测范围说明 |
| 失败 | 红色结果条 + 服务端诊断摘要 + 重试；不暴露密钥与内部堆栈 |
| 不支持 | 按钮置灰 + 「该类型无连接探针」说明 |

### 6.5 列表相关

| 状态 | 呈现 |
|---|---|
| 加载 | 表格骨架，保留表头 |
| 空 | 空态插画 + 「新建提供商」主操作 + 一句话说明支持的四类 |
| 筛选无结果 | 「无匹配提供商」+ 清除筛选按钮，不显示新建空态插画 |
| 错误 | 错误结果页 + 重试，保留筛选条件 |
| 删除 | 二次确认，展示名称与所属组织；删除中行内 loading |
| 批量启停 | 工具栏按钮组，失败逐行提示，成功的行即时更新状态 |

### 6.6 草稿

| 状态 | 呈现 |
|---|---|
| 无草稿 | 不显示提示 |
| 有草稿 | 顶部信息条，说明保存时间与类别 |
| 恢复 | 回填全部字段并聚焦第一个可编辑字段 |
| 丢弃 | 二次确认后清空草稿与本地存储 |

## 7. 交互流程

### 7.1 新建

1. 用户在列表页点击「新建提供商」。
2. 页面加载权限与组织列表；无权限直接 403，不渲染表单。
3. 展示四张类别卡片，默认无选中；具备单一类别权限时自动选中该类别。
4. 用户选择类别后，页面显示对应字段组，页头标题切换为「新建 X 提供商」。
5. 用户填写基础信息；组织字段在平台管理员场景下必填，非平台管理员锁定为当前组织。
6. 类型选择驱动类型参数区渲染；切换类型触发字段清理与凭据清空提示。
7. 提交前做客户端校验：必填、格式、跨字段一致性；失败则滚动到首个错误字段。
8. 提交中锁定表单；成功跳转详情并提示；部分成功展示告警条与重试入口。

### 7.2 编辑

1. 从列表行操作或详情深链进入。
2. 加载详情：托管类型进入只读态并展示控制台跳转；非托管类型可编辑。
3. 组织与名称只读（创建后不可变更），类别在托管类型下锁定。
4. 密文字段默认空值 + 「已设置」掩码；用户不输入即保持原值。
5. 保存走字段级补丁语义，仅提交发生变化的字段；保存成功后停留当前页并刷新详情。

### 7.3 连接测试

1. 用户点击「测试连接」。
2. 校验必填凭据是否齐备；不齐备则就地提示并聚焦缺失字段。
3. 发起探测，展示测试中状态；超时后给出超时说明与重试。
4. 结果分为成功、失败、不支持三类；失败展示诊断摘要与建议（检查端点、凭据、网络出口）。

### 7.4 启停与删除

- 启停：行内或页头按钮，二次确认文案说明影响（引用该提供商的登录项将不可用）。
- 删除：二次确认展示名称与组织；存在引用时服务端拒绝，前端提示「仍被引用」并给出查看引用入口。

### 7.5 旧链接进入

历史链接进入后立即重定向到统一页并保留 `organizationId` 与 `category`；页面不展示「旧版入口已弃用」的技术提示，仅在类别卡片上高亮已选类别。

## 8. 校验与错误

### 8.1 字段级规则

| 字段族 | 规则 | 失败文案要点 |
|---|---|---|
| 名称 | 必填、长度上限、同组织内唯一 | 说明唯一性范围是「当前组织」 |
| 显示名 | 必填（验证码类别除外） | 说明该名称会出现在登录页与审计 |
| Client ID / Site Key | 必填、无空白字符 | 指向提供方控制台字段名 |
| 密文 | 必填（新建）、长度下限 | 不回显已输入内容 |
| URL | 绝对地址、协议白名单 | 说明允许协议 |
| 端口 | 1–65535 整数 | 就地提示取值范围 |
| Endpoint | 主机名或绝对地址 | 说明是否需要协议前缀 |
| HTTP 头 | 键非空、键唯一、值不含换行 | 行级错误 |
| 正则类 | 可编译 | 编译失败即错误，不回退为忽略 |

### 8.2 跨字段规则

- 身份类：`clientId` 与 `clientSecret` 必须同填；SAML 必须提供证书或元数据地址之一。
- 通知类：`webhookUrl` 与渠道凭据互斥；SMTP 的 host、port、from 必须同时提供。
- 人脸识别：`accessKeyId` 与 `accessKeySecret` 必须同填。
- 通知投递目标：`dedicated` 与 `unified` 只能选其一，切换时清理另一侧的字段。

### 8.3 服务端错误映射

| 服务端信号 | 前端呈现 |
|---|---|
| 422 + `meta.managedBy` | 顶部告警条：该类型由专用控制台托管 + 跳转按钮；不展示字段级红字 |
| 422 字段错误 | 定位到对应字段并标红，页头错误摘要显示数量 |
| 409 冲突（名称重复） | 名称字段标红 + 「当前组织已存在同名提供商」 |
| 403 | 顶部错误条展示所需权限键，禁用提交 |
| 5xx / 超时 | 顶部错误条 + 重试；保留输入，不清空密文掩码状态 |

### 8.4 幂等与重复提交

创建与更新均需提交幂等键；提交按钮在请求未结束前保持 loading 且不可再次触发。刷新或返回时若存在未完成提交，提示「上次提交结果未知」，引导查看详情而非自动重试。

### 8.5 providerType 写入闭集（E2E F4）

新建与修改 provider 时，`providerType` 必须命中闭集注册键、别名、驼峰/snake 变体或第三方 OAuth 目录厂商；未注册值返回 422 `unprocessable_entity`，`details` 带 `{field:"providerType", value, allowed}`，不再退化为 `kind=custom` 静默入库。读取既有行仍按 `canonicalIdentityKind` 兜底，保证旧数据可管理。

## 9. 权限

| 动作 | 权限键 | UI 表现 |
|---|---|---|
| 查看列表/详情 | `providers:read` 或对应专用 `*:read` | 菜单与路由可见 |
| 新建统一类别 | `providers:write` | 主按钮可用 |
| 新建专用类别 | `captcha-providers:write` / `face-id-providers:write` / `notification-providers:write` | 类别卡片与下拉项可用 |
| 编辑 | `providers:write` 或对应专用 `*:write` | 保存按钮可用 |
| 启停 | 同上 | 启停按钮可用 |
| 删除 | `providers:delete` 或对应专用 `*:delete` | 删除按钮可用 |
| 测试连接 | 读权限 | 测试按钮可用 |
| 密钥轮换 | 写权限 + 二次确认 | 轮换入口可用 |

补充规则：

1. 权限键以 `providers:*` 为唯一族，旧族在 OpenAPI 标记为 deprecated 并保留别名映射；前端不新增旧键判断。
2. 平台管理员可切换组织；非平台管理员隐藏组织选择器并锁定当前组织。租户来源以服务端可信租户裁决为准，查询参数中的 `organizationId` 不作为授权依据。
3. 无权限访问详情时返回 403；不存在返回 404，两者文案区分，避免通过错误码探测资源存在性。

## 10. 响应式与可访问性

### 10.1 响应式

| 断点 | 布局 |
|---|---|
| ≥1280px | 左侧分区导航 + 两列表单，页头主操作靠右 |
| 1024–1279px | 左侧导航 + 两列表单，页头操作换行 |
| 768–1023px | 导航收为横向 chips，表单单列 |
| <768px | 单列 + 底部固定主按钮，次要操作进溢出菜单 |

### 10.2 可访问性

- 每个输入都有显式 `label` 关联，占位符不作为唯一标签。
- 错误摘要使用 `role="alert"` 并聚焦首个错误字段；字段错误通过 `aria-describedby` 关联。
- 密文字段提供「显示/隐藏」按钮，键盘可操作，状态通过 `aria-pressed` 暴露。
- 分区导航为 `nav` 语义，当前分区通过 `aria-current` 标记。
- 类型切换导致的字段清理通过 `aria-live="polite"` 播报。
- 颜色对比度满足正文与占位符的可读下限；禁用态不用纯灰文字承载必要信息。

## 11. 与后端接口的契约建议

### 11.1 读取契约

`GET /api/v1/providers/{id}` 在现有字段基础上补充：

```json
{
  "id": "…",
  "family": "identity",
  "kind": "oidc",
  "variant": "wecom_third",
  "managed": { "by": "dedicated", "consolePath": "/notification-providers" },
  "capabilities": { "canTest": true, "canRotateSecret": true, "canEnable": true },
  "sections": [
    { "key": "credentials", "fields": ["clientId", "clientSecret"] }
  ],
  "secretState": [
    { "field": "clientSecret", "set": true, "masked": "******", "rotatable": true }
  ]
}
```

约束：`family/kind/variant` 与 `sections` 由服务端裁剪后返回，前端不自行推导字段可见性；`secretState` 只返回是否设置与掩码，不返回任何明文片段。

### 11.2 字段元数据契约

新增 `GET /api/v1/providers/field-schema?category={category}`（或由 `provider-kinds` 与 `provider-fields` 注册表生成同等资源），返回分区、字段、必填、密级、控件类型、可见条件与校验器标识。前端渲染与后端校验共用同一份定义，任何一侧新增字段必须先改注册表。

### 11.3 写入契约

- 创建：`POST /api/v1/providers`，请求体包含 `family/kind` 与字段组；服务端按 `managed_via` 拒绝托管 kind 并返回 422 + `meta.managedBy`。
- 更新：`PATCH /api/v1/providers/{id}` 采用字段级补丁，仅提交变化字段；密文字段缺省表示保持不变，显式传 `null` 表示清除。
- 兼容外壳：`/api/v1/captcha-providers`、`/api/v1/face-id-providers`、`/api/v1/notification-providers` 保留路径与权限键，内部委托统一服务；响应体与统一端点保持同构，差异仅在字段裁剪。
- 连接测试：`POST /api/v1/providers/{id}/test-connection` 返回 `{ status: "ok" | "failed" | "unsupported", latencyMs, detail }`；`unsupported` 用于无探针类型，前端据此禁用按钮而不是伪装成功。
- 幂等：创建与更新接受 `Idempotency-Key`；重复键返回首次结果。
- 并发：更新支持 `If-Match`（ETag 或版本号），冲突返回 409 并附最新版本摘要。

### 11.4 错误码建议

| 错误码 | 语义 | 前端处理 |
|---|---|---|
| `PROVIDER_KIND_MANAGED` | 托管类型禁止在统一端点写入 | 顶部告警 + 控制台跳转 |
| `PROVIDER_FIELD_INVALID` | 字段级校验失败，附字段路径 | 定位字段标红 |
| `PROVIDER_TEST_UNSUPPORTED` | 该类型无连接探针 | 禁用测试按钮 |
| `PROVIDER_IN_USE` | 存在引用不可删除 | 展示引用清单入口 |
| `PROVIDER_NAME_CONFLICT` | 同组织名称重复 | 名称字段标红 |

错误响应需携带稳定 `code` 与字段路径，前端禁止按自然语言匹配错误。

## 12. 验收标准

下表编号为设计验收判据，用于本规格的评审与回归勾选，不复用 `docs/acceptance-criteria.md` 的契约 AC 编号；正式 AC 需由产品与测试负责人在验收条件文档中单独登记。

| 编号 | 判据 | 验证方式 |
|---|---|---|
| UXP01 | 四个历史新建路径访问后均落到 `/providers/new` 且保留 `organizationId` 与 `category` | 路由单测 + 手工点击 |
| UXP02 | 新建页对四类提供商使用同一页面框架与同一分区清单 | 组件测试断言分区数量与顺序 |
| UXP03 | 类别切换后仅保留身份字段，上一类别的凭据与渠道字段不出现在请求体 | 载荷单测 |
| UXP04 | 托管 kind 在新建可选集中不可选，直接访问时展示托管说明与控制台跳转 | 组件测试 + 422 契约测试 |
| UXP05 | 密文字段回显为掩码，留空保存不改变原值 | 集成测试断言请求体不含密文字段 |
| UXP06 | 提交中表单锁定且幂等键固定，重复点击不产生第二次写入 | 组件测试 |
| UXP07 | 部分成功场景展示 `providerId` 与重试入口，不自动跳转 | 组件测试 |
| UXP08 | 连接测试四态（未测/测试中/成功/失败）与不支持态文案完整 | 组件测试 |
| UXP09 | 仅具备专用创建权限时主按钮文案与目标携带正确 `category` | 权限矩阵用例 |
| UXP10 | 390px 与 1440px 两个视口下无横向滚动，主操作可达 | 视口回归 |
| UXP11 | 键盘可完成新建全流程，错误摘要可被读屏播报 | a11y 用例 |
| UXP12 | 页面字段可见性与校验 100% 来自字段注册表，无按 kind 的前端分支 | 代码审查 + 注册表一致性门禁 |

## 13. 待确认项

| 编号 | 问题 | 责任角色 | 阻塞原因 | 关闭条件 |
|---|---|---|---|---|
| Q-PROV-01 | 验证码类别无 `displayName` 列，统一页是否以「名称」兼任显示名，或补列 | 架构负责人 | 涉及 Schema 变更与回滚 | 给出裁决并同步 Schema 声明 |
| Q-PROV-02 | LDAP（`managed_via: /api/v1/ldaps`）是否并入统一新建入口 | 架构负责人 | 目录控制台字段差异较大 | 明确纳入或显式排除并写入注册表 |
| Q-PROV-03 | 旧专用权限键的 deprecated 期限与别名下线窗口 | 安全负责人 | 影响既有策略与审计口径 | 给出时间窗与迁移说明 |
| Q-PROV-04 | 人脸识别是否整体迁移到统一入口，或长期保留专用控制台 | 产品负责人 | 涉及历史数据与凭据迁移 | 明确目标归属并更新 `provider-kinds.yaml` |
| Q-PROV-05 | `Payment`、`Face ID` 等 `creatable: false` 类别的历史行在新入口中的可读路径 | 产品负责人 | 与渠道配置控制台职责重叠 | 给出「只读查看 + 跳转」的统一规则 |
| Q-PROV-06 | 连接测试超时阈值与重试次数是否按类型区分 | 架构负责人 | 依赖外部渠道 SLA | 给出分类型阈值表 |

## 14. P0-4 测试连接目标契约（2026-12-22 增量）

### 14.1 两个端点与使用场景

| 端点 | 场景 | 凭据来源 | 审计事件 |
|---|---|---|---|
| `POST /api/v1/providers/{id}/test-connection` | 已保存 Provider 详情/列表行测试 | 服务端解密后的已保存配置；掩码回写不改变原值 | `provider.test_saved` |
| `POST /api/v1/providers/test-connection` | 新建/编辑表单在保存前测试未保存配置 | 请求体内临时 secret；仅存于请求上下文和内存 | `provider.test_unsaved`（不得记录 secret 明文） |

集合级路由必须在路由声明中处理与 `{id}` 路由的优先级，避免把字面量 `test-connection` 当成 Provider ID。两端点复用 `providers:write` 或对应专用 Provider 写权限；跨租户 Provider ID 返回 404 并写拒绝审计。

### 14.2 分级结果

结果枚举统一为：`ok`、`field_validation_failed`、`unreachable_timeout`、`upstream_auth_failed`、`upstream_forbidden_or_not_found`、`rate_limited`、`unsupported_structural_only`。

- `ok` 只表示本次探针完成最小握手/鉴权或约定成功条件，不代表全部 128 个 kind 已完成真实联调。
- `unsupported_structural_only` 表示只完成配置结构/必填/格式校验，UI 必须使用中性或警告样式，不得显示“连接成功”。
- 超时、认证失败、禁止/不存在、限流必须有可区分文案和可排查的 request/trace ID；不得把上游 401/403/404 压成无差别的 500。

### 14.3 安全护栏

临时 secret 不入库、不进入日志/审计明文、不进入 URL/query、不写入前端持久化存储；请求结束后引用应释放。探针默认硬拒绝 loopback、link-local、云元数据地址、多播和明显非目标地址；RFC1918 私网默认拒绝，仅允许在非生产环境通过 `PROVIDER_PROBE_ALLOW_PRIVATE_NETWORK=true` 显式放宽。连接超时 3 秒、总超时 8 秒、读取响应体上限 1MiB；重定向必须重新执行 SSRF 校验。

频控采用 actor 与 tenant 双桶，超限返回 429 和 `Retry-After`。审计只记录 Provider ID/类别、目标主机的脱敏摘要、结果分类、耗时、actor、租户、requestId/traceId；不得记录完整 URL 中的 token、用户名密码或 Authorization 头。

### 14.4 前端状态与验收

Provider 表单/详情必须区分“未测试、测试中、成功、业务失败、仅结构校验、限流/超时”六种呈现；按钮在请求中防重复提交，离开页面或卸载时取消过期状态更新。错误文案只能引用 `contracts/registries/errors.yaml` 与生成错误字典，不手抄错误码。正式验收见 [AC-PDX-005](../../acceptance-criteria.md) 和 [AC-PDX-006](../../acceptance-criteria.md)；新增路由、错误码、权限、审计事件或 env 必须随实现 PR 同步注册表、OpenAPI、help/i18n 与生成物。
