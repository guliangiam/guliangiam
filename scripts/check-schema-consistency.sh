#!/usr/bin/env bash
# ────────────────────────────────────────────────────────────────────────────────
# check-schema-consistency.sh
#   唯一事实源门禁：contracts/schema/*.yaml → DDL 生成物必须零差异。
#   ADR-022 出口条件：YAML 声明式 schema 与运行时 DDL 是逐字节同源。
#
#   检查项：
#     1. python3 scripts/gen_schema.py --dialect postgresql --check
#        内部会读取所有 contracts/schema/*.yaml，重新生成全部产物并与工作区
#        逐字节 diff：db/generated/postgresql/current.up.sql（当前态渲染）、
#        db/postgresql/V1__*.sql（冻结基线），以及 V2+ 增量迁移与回滚。
#        任何一个文件有差异 = 退出码 1 + 打印哪个文件不同。
#
#   诊断契约（OPEN-API-123）：
#     - 生成器失败时本脚本必须非零退出，并至少输出一行可定位诊断：
#       「依赖缺失」输出缺失依赖名与前置命令，「产物漂移」输出差异文件名。
#     - 生成器不可执行（缺前端依赖等）与产物漂移必须区分为不同分类，
#       不得让两者共用同一个无诊断的非零退出。
#
#   用法：
#     bash scripts/check-schema-consistency.sh
#
#   失败时修复流程：
#     产物漂移 → python3 scripts/gen_schema.py --dialect postgresql --all
#     依赖缺失 → pnpm --dir web install
#     两者之后重跑本脚本确认
# ────────────────────────────────────────────────────────────────────────────────

# 输入：contracts/schema/*.yaml、db/generated/postgresql/current.up.sql、db/postgresql/V*.sql、db/rollback/
# 输出：PASS/FAIL + 诊断分类 + 缺失依赖名或差异文件名
# --check 行为：无 --check；内部调用 gen_schema.py --check
# 消费方：独立脚本、CI
set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BOLD='\033[1m'
NC='\033[0m' # No Color

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
cd "${REPO_ROOT}"

echo "=========================================="
echo "  Schema 一致性门禁 (ADR-022)"
echo "=========================================="
echo ""

GEN_SCHEMA="${SCRIPT_DIR}/gen_schema.py"

if [ ! -f "${GEN_SCHEMA}" ]; then
    echo -e "${RED}FAIL: ${GEN_SCHEMA} 不存在${NC}"
    exit 1
fi

if ! command -v python3 &>/dev/null; then
    echo -e "${RED}FAIL: python3 未安装${NC}"
    exit 1
fi

# 输出必须先落到临时文件再判定：`out=$(cmd)` 在 `set -e` 下会先触发 errexit，
# 使失败分支的分诊断永远不可达（OPEN-API-123 的静默失败根因）。
CHECK_LOG="$(mktemp "${TMPDIR:-/tmp}/schema-consistency.XXXXXX")"
trap 'rm -f "${CHECK_LOG}"' EXIT

set +e
python3 "${GEN_SCHEMA}" --dialect postgresql --check >"${CHECK_LOG}" 2>&1
CHECK_RC=$?
set -e

print_captured() {
    # 最多回显 40 行，避免把整份生成日志灌进 CI；诊断行本身已单独打印。
    tail -n 40 "${CHECK_LOG}" | sed 's/^/    /'
}

if [ "${CHECK_RC}" -eq 0 ]; then
    echo -e "${GREEN}${BOLD}PASS${NC} Schema 一致性门禁"
    sed 's/^/  /' "${CHECK_LOG}"
    echo ""
    echo "→ 所有 DDL 生成物与 contracts/schema/*.yaml 零差异"
    exit 0
fi

echo -e "${RED}${BOLD}FAIL${NC} Schema 一致性门禁"

# ── 失败分类：依赖缺失 / 产物漂移 / 未知 ────────────────────────────────────
DEP_PATTERN='未找到 oxfmt|pnpm install|ModuleNotFoundError|No module named|command not found'
DRIFT_PATTERN='不一致 →|缺少.*生成物 →|生成物与声明式 Schema 不一致'

if grep -qE "${DEP_PATTERN}" "${CHECK_LOG}"; then
    DIAG_LINE="$(grep -E "${DEP_PATTERN}" "${CHECK_LOG}" | head -n 1 || true)"
    echo "  分类: 生成器依赖缺失（不是产物漂移）"
    echo "  诊断: ${DIAG_LINE:-生成器因缺少依赖退出，详见下方原始输出}"
    echo "  前置: pnpm --dir web install"
    echo "  说明: 本分类不代表 Schema 与 DDL 一致，零差异结论仍然缺失。"
elif grep -qE "${DRIFT_PATTERN}" "${CHECK_LOG}"; then
    echo "  分类: 生成物与声明式 Schema 不一致（产物漂移）"
    echo "  诊断:"
    grep -E "${DRIFT_PATTERN}" "${CHECK_LOG}" | sed 's/^/    - /' || true
elif [ -s "${CHECK_LOG}" ]; then
    DIAG_LINE="$(tail -n 1 "${CHECK_LOG}")"
    echo "  分类: 生成器异常退出（未匹配已知分类，退出码 ${CHECK_RC}）"
    echo "  诊断: ${DIAG_LINE}"
else
    echo "  分类: 生成器异常退出且无输出（退出码 ${CHECK_RC}）"
    echo "  诊断: 生成器未产生任何输出，请直接运行 python3 scripts/gen_schema.py --dialect postgresql --check 复现"
fi

echo ""
echo "  原始输出（末 40 行）："
print_captured
echo ""
echo -e "${YELLOW}修复流程：${NC}"
echo "  python3 scripts/gen_schema.py --dialect postgresql --all   # 产物漂移"
echo "  pnpm --dir web install                                     # 依赖缺失"
echo "  bash scripts/check-schema-consistency.sh                   # 再跑一次确认"
exit 1
