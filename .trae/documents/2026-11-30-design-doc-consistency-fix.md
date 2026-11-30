# 设计文档事实一致性修正

## 审查发现与修正

| 文档 | 原问题 | 修正 |
| --- | --- | --- |
| `docs/GuliangIAM-开发规范.md` | 将附录 C 描述为错误码定义源 | 明确 `contracts/registries/errors.yaml` 是应用/协议错误码唯一登记源，附录 C 仅为生成投影 |
| `docs/acceptance-criteria.md` | 错误码验证锚点指向生成附录 | 锚点改为注册表与 `internal/platform/errors/errors.go` |
| `docs/architecture/api-surfaces.md` | entries transcript `limit` 写成 1-500 | 按运行时代码修正为 1-200，超限 422 |
| `docs/architecture/layers.md` | 目标事件总线仍写 Kafka，与系统设计矛盾 | 统一为 NATS JetStream，并保持“拆分信号触发后”的目标态限定 |
| `docs/architecture/layers.md` | 同一章节的事件消费者拆分阈值分别为 `≥ 5` 与 `> 5` | 统一为 `≥ 5`，避免边界系统数出现两种拆分决策 |
| `docs/architecture/system-overview.md` | 架构图将 Kafka 作为未来事件总线 | 三处图节点、连线和分类统一为 NATS JetStream |
| `docs/requirements/README.md` | 认证 P99 写成 500ms | 与 non-functional §1.1 统一为 100ms |
| `docs/requirements/functional.md` | 角色创建示例把 body organizationId 当归属依据 | 改为可信会话/scope 裁决，明确 body 参数不构成归属依据 |

## 验证证据

- `python3 scripts/gen_registry_md.py --check`：18 个注册表渲染零差异。
- `bash scripts/check-doc-facts.sh`：通过。
- `python3 scripts/check-doc-links.py`：662 个链接，0 broken。
- `python3 scripts/check-doc-redlines.py`：103 个 Markdown 文件，0 命中。
- `python3 scripts/check-i18n-keys.py`：通过。
- `bash scripts/check-openapi-contract.sh`：561 paths、776 operations、252 distinct refs、0 dangling。
- `bash scripts/check-layers.sh`：ALL CHECKS PASSED。

## 已知外部阻塞

`docs/traceability-matrix.md` 存在其他会话暂存的 200 AC 版本，而当前文档扫描为 203 AC。本次未覆盖该外来暂存文件；`gen_traceability.py --check` 的差异需由该文件责任会话收口。
