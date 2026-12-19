# db/rollback —— 结构回滚脚本目录说明

本目录存放 `scripts/gen_schema.py` 生成的结构回滚脚本，**生成物，禁止手工编辑**。

## 命名约定

- 文件名：`V{N}__{desc}.down.sql`（单点 `.down.sql`），与 `db/postgresql/V{N}__{desc}.sql` 同名配对。
- 路径唯一来源：`scripts/check-migrations.sh`（配对与顺序校验）与 `scripts/dev/check-rollback-independence.sh`（执行验证）均按此约定解析。
- 生成器常量 `scripts/gen_schema.py` 中的 `ROLLBACK_DDL` / `MYSQL_ROLLBACK_PATH` 仍写 `__down.sql`，属待统一的命名漂移（`OPEN-API-122`）。

## V1 基线不回滚

V1 是一次性冻结的全量基线，**不生成 down 脚本**（`ADR-022` 决策 8）：

- 回滚方式：按备份快照或 PITR 重建库，而不是执行 down。
- 门禁语义：`check-migrations.sh` 对 V1 缺 down 输出 “冻结基线 forward-only” 的 pass；`check-rollback-independence.sh` 在 V1 down 缺失时打印 `PASS: V1 forward-only baseline, rollback by restore` 并跳过，不判失败。
- 若将来另行物化 V1 down，必须同时修改 ADR-022 决策 8 与上述两个门禁，不允许只放脚本不改判定。

## 生成与验证

```bash
python3 scripts/gen_schema.py --dialect postgresql --all   # 重新生成 V2+ 正/回滚
bash scripts/check-migrations.sh                           # 配对、顺序、V1 forward-only
DATABASE_URL='postgres://.../<隔离库>' ALLOW_SCHEMA_RESET=1 \
  bash scripts/dev/check-rollback-independence.sh          # 逐版本 down 执行验证
```

回滚只做结构回退，不负责业务数据；数据恢复以备份为准（`docs/operations/rollback.md`）。
