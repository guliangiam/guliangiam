# 旧账本 CSV 导出状态：缺失（C1 沙箱无可用旧库 DSN）

- 纪元：`DEV-BASELINE-FOLD-20261221`
- 导出时间：2026-12-21（UTC+8 工作会话）
- 状态：**未获得任何仍需保留的共享 dev/CI PostgreSQL 旧库只读 DSN，因此没有真实账本行可导出。**
- 本目录的 `schema_migrations.UNAVAILABLE.csv` 仅保留设计 §3.3 规定的 CSV 表头：

```csv
kind,version,name,checksum,applied_at,execution_ms
```

## 已执行的可用性检查（不记录任何 DSN 值）

- PostgreSQL MCP profile 列表为空；尝试连接隐式 `default` profile 返回 `Profile with ID 'default' not found`。
- 当前 shell 中 `DATABASE_URL`、`POSTGRES_DSN`、`POSTGRES_TEST_DSN`、`DB_DSN`、`GIAM_TEST_PG_DSN`、`POSTGRES_APP_TEST_DSN`、`POSTGRES_RLS_TEST_DSN` 均未设置。
- 本机无 `psql` / `pg_dump` 客户端。
- 工作区 `cred/` 是密码学/凭据类型的 Go 源码目录，不是数据库连接凭据目录。

## 处置纪律

1. 该表头文件**不是**真实账本导出，不得在 `FOLD-MANIFEST.yaml` 或评审报告中表述为“账本已导出”。
2. 真实共享 dev/CI 库的 `guliangiam.schema_migrations` 只读 CSV 与可选 `--data-only` 备份仍需在获得授权的只读 DSN 后按设计 §3.3 补录到本目录，并重新生成 `SHA256SUMS` 与归档提交（或经评审接受后续补录提交）。
3. 禁止把 DSN、口令、`.env`、连接串写入归档或 Git 历史。
4. 若旧库无法提供只读导出，旧库恢复只能依赖各库自身的 `pg_dump -Fc` / 云快照备份；该未验证边界必须保留到 C2/C4 评审。
