# SQL list/COUNT 检查器字符串拼接误报修复

## 根因

`internal/infra/postgres/usernotifications/sql.go` 的列表查询使用 Go 字符串常量拼接：

```go
SELECT ` + notificationColumns + `
```

旧检查器仅捕获首个 raw string，得到不完整的 `SELECT notificationColumns`，无法提取 WHERE，从而误报列表与 COUNT 过滤条件不一致。实际两条查询的 WHERE 完全一致。

## 修复

- `scripts/check-sql-columns.py` 新增 `go_const_strings`，递归解析由 raw string、同文件 Go 字符串常量及单行函数调用片段组成的表达式；无法解析的配对查询明确失败，不再静默跳过。
- WHERE/HAVING 提取不再依赖换行，按括号层级与查询边界处理单行 SQL、CTE、派生表、嵌套 EXISTS 和 `{ORDER_BY}` 模板。
- 查询常量配对支持导出名称大小写，并修正 `querySearchX` 与 `queryCountSearchX`，避免误配 `queryCountX`。
- 不修改通知仓储 SQL，不放宽 known-red 基线。
- `scripts/test_check_sql_columns.py` 覆盖：
  - 拼接列片段且过滤条件一致时不误报；
  - 列表与 COUNT 真实过滤漂移仍报告违规；
  - 带类型常量、函数片段参数、单行 SQL、Search/导出名称配对；
  - CTE、派生表、嵌套 EXISTS、HAVING；
  - 未知依赖与循环引用明确报错，不静默漏检。

## 证据

- `python3 -m unittest scripts/test_check_sql_columns.py -v`：11 个用例通过。
- `python3 scripts/check-sql-columns.py`：164 张表、48 对 list/COUNT 查询通过。
- 修复前复现：拼接常量用例失败，真实漂移用例通过。
- `git diff --check`：通过。

## 边界

完整 `verify-docs.sh` 已通过 SQL 静态检查与真实 PostgreSQL 重放（隔离库 `guliangiam_fk_review_20261130`，888 条语句 prepared、527 个调用点参数数量检查通过），随后由 `check-error-semantics` 的另外 6 处既有错误码问题阻断；该阻断不属于本修复范围，转入独立任务。
