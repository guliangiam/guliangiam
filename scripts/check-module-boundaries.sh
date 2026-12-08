#!/usr/bin/env bash
# check-module-boundaries.sh — IAM / AI Gateway / Commerce 有界上下文边界检查
#
# 依据：docs/GuliangIAM-开发规范.md、.trae/documents/iam-extraction-A-roadmap.md
# 事实源：真实 import 图（go list .Deps），不读声明、不读文档。
#
# 冻结的三个上下文包清单（P0 基线，见 .trae/documents/iam-extraction-A-baseline.md）：
#   AI Gateway : domain/{aigateway,agents,mcpservers,metering,llm_api_keys}
#                app/{aigateway,agents,mcpservers,metering}
#   Commerce   : domain/{orders,payments,plans,pricings,products,subscriptions,coupons,transactions,pay_recon_items}
#                app/{orders,payments,plans,pricings,products,subscriptions,coupons,transactions}
#   IAM Core   : 其余 internal/domain/*、internal/app/*，以及 platform/auditoutbox
#   Shared/HUB : domain/providers、app/providers（双用内核）；domain/uow、app/uow*（组合枢纽）；
#                infra/*、bootstrap/*、transport/*、platform/*（除 auditoutbox）
#
# 注意（与 roadmap 的差异，以代码为准）：domain/models 是 Casbin 授权模型（IAM），
# 不是 AI 的 LLM 模型；因此 models 归 IAM，不归 AI。
#
# 检查项：
#   A. IAM Core → AI/Commerce 反向依赖（传递，违反数 = 命中源包数量）
#   B. AI ↔ Commerce 直接/传递依赖（传递，违反数 = 命中源包数量，两个方向合并）
#   C. 两条必须切断的直连边：app/orders→domain/payments、app/providers→domain/aigateway
#   D. 共享 provider 内核纯净（直连）：domain/providers、app/providers 不得 import
#      AI 域或 Commerce 业务域。例外：domain/payments 是支付族「连接配置」实体
#      （ADR-035/037：支付 Provider 走统一注册层与支付族明细表），属 provider-connection
#      关注面，不算 Commerce 业务编排；该例外是有意为之，不放宽其它 Commerce 业务域。
#
# 用法：
#   bash scripts/check-module-boundaries.sh            # 只报告（默认，exit 0）
#   bash scripts/check-module-boundaries.sh --strict   # 有违规时 exit 1（供 P4 接入 CI）
#   bash scripts/check-module-boundaries.sh --dir .    # 指定仓库根
#
# 退出码：report 模式恒为 0；strict 模式违规数决定（0 通过）。
set -euo pipefail

ROOT="."
STRICT=0
while [ $# -gt 0 ]; do
  case "$1" in
    --strict) STRICT=1; shift ;;
    --dir) ROOT="$2"; shift 2 ;;
    -h|--help) sed -n '1,40p' "$0"; exit 0 ;;
    *) echo "unknown arg: $1" >&2; exit 2 ;;
  esac
done

cd "$ROOT"
MOD="$(go list -m)"
TMPD="$(mktemp -d)"
trap 'rm -rf "$TMPD"' EXIT

# --- 1) 生成 内部包 → 上下文 分类映射 ---
go list ./internal/... 2>/dev/null | while IFS= read -r p; do
  rel="${p#"$MOD"/}"
  short="${rel#internal/}"
  case "$short" in
    domain/aigateway|domain/agents|domain/mcpservers|domain/metering|domain/llm_api_keys|\
    app/aigateway|app/agents|app/mcpservers|app/metering)
      echo "$p|AI" ;;
    domain/orders|domain/payments|domain/plans|domain/pricings|domain/products|\
    domain/subscriptions|domain/coupons|domain/transactions|domain/pay_recon_items|\
    app/orders|app/payments|app/plans|app/pricings|app/products|app/subscriptions|\
    app/coupons|app/transactions)
      echo "$p|COMMERCE" ;;
    domain/providers|app/providers)
      echo "$p|SHARED" ;;
    domain/uow|app/uow|app/uow/*)
      echo "$p|HUB" ;;
    platform/auditoutbox)
      echo "$p|IAM" ;;
    infra/*|bootstrap/*|transport/*|platform/*)
      echo "$p|SHARED" ;;
    domain/*|app/*)
      echo "$p|IAM" ;;
    *)
      echo "$p|OTHER" ;;
  esac
done > "$TMPD/classes.txt"

# --- 2) 生成传递依赖快照：pkg|dep1,dep2,... ---
go list -f '{{.ImportPath}}|{{join .Deps ","}}' ./internal/... 2>/dev/null > "$TMPD/deps.txt"

# --- 3) 计算违规 ---
awk -F'|' -v MOD="$MOD" '
  # 读取分类
  FNR==NR { cls[$1]=$2; next }
  {
    src=$1; cls_src=cls[src]
    rel=substr(src,length(MOD)+2)
    # 测试夹具包（*/mock）不是生产反向依赖源，不计入 A/B。
    if (rel ~ /\/mock$/) next
    n=split($2, deps, ",")
    ai=0; com=0; ex_ai=""; ex_com=""
    for (i=1;i<=n;i++) {
      d=deps[i]; c=cls[d]
      if (c=="AI") { ai=1; if (ex_ai=="") ex_ai=substr(d,length(MOD)+2) }
      else if (c=="COMMERCE") { com=1; if (ex_com=="") ex_com=substr(d,length(MOD)+2) }
    }
    if (cls_src=="IAM") {
      if (ai||com) { A++; if (A<=60) { evidence[A]=substr(src,length(MOD)+2)" -> " (ex_ai!=""?ex_ai:"") (ex_ai!=""&&ex_com!=""?" , ":"") (ex_com!=""?ex_com:"") } }
    } else if (cls_src=="AI") {
      if (com) { B++; if (B<=60) evidenceB[B]=substr(src,length(MOD)+2)" -> "ex_com }
    } else if (cls_src=="COMMERCE") {
      if (ai) { B++; if (B<=60) evidenceB[B]=substr(src,length(MOD)+2)" -> "ex_ai }
    }
    # 直连边（.Deps 是传递闭包，需用 Imports 判直连；这里用精确包出现的近似，直连单独在 next 段判定）
  }
  END {
    print "__A__=" A+0
    print "__B__=" B+0
    for (i=1;i<=A && i<=60;i++) print "A\t" evidence[i]
    for (i=1;i<=B && i<=60;i++) print "B\t" evidenceB[i]
  }
' "$TMPD/classes.txt" "$TMPD/deps.txt" > "$TMPD/result.txt"

A=$(awk -F= '/^__A__=/{print $2}' "$TMPD/result.txt")
B=$(awk -F= '/^__B__=/{print $2}' "$TMPD/result.txt")

# --- 4) 直连边（用 .Imports，非传递） ---
go list -f '{{.ImportPath}}|{{join .Imports ","}}' ./internal/... 2>/dev/null > "$TMPD/direct.txt"
C=0
DIRECT_ROWS=""
check_direct() {
  local src="$MOD/$1" tgt="$MOD/$2" label="$1 -> $2"
  if awk -F'|' -v s="$src" -v t="$tgt" '$1==s{ n=split($2,a,","); for(i=1;i<=n;i++) if(a[i]==t){print "hit"; exit} }' "$TMPD/direct.txt" | grep -q hit; then
    C=$((C+1)); DIRECT_ROWS="${DIRECT_ROWS}  ${label}"$'\n'
  fi
}
check_direct "internal/app/orders" "internal/domain/payments"
check_direct "internal/app/providers" "internal/domain/aigateway"

# --- 5) 共享 provider 内核纯净（D，直连） ---
# domain/payments 故意不在禁止列表内：它是支付族连接配置（ADR-035/037）。
KERNEL_D=0
KERNEL_ROWS=""
KERNEL_FORBIDDEN='internal/domain/(aigateway|agents|mcpservers|metering|llm_api_keys|orders|plans|pricings|products|subscriptions|coupons|transactions|pay_recon_items)|internal/app/(aigateway|agents|mcpservers|metering|orders|plans|pricings|products|subscriptions|coupons|transactions)'
check_kernel() {
  local src="$MOD/$1"
  local hits
  hits=$(awk -F'|' -v s="$src" '$1==s{print $2}' "$TMPD/direct.txt" \
    | tr ',' '\n' | grep -E "$KERNEL_FORBIDDEN" | sed "s|^$MOD/||" | paste -sd', ' - || true)
  if [ -n "$hits" ]; then
    KERNEL_D=$((KERNEL_D + 1))
    KERNEL_ROWS="${KERNEL_ROWS}  $1 -> ${hits}"$'\n'
  fi
}
check_kernel "internal/domain/providers"
check_kernel "internal/app/providers"

TOTAL=$((A + B + C + KERNEL_D))

echo "=========================================="
echo "  GuliangIAM 模块边界检查 (go list import graph)"
echo "=========================================="
echo "  A. IAM Core -> AI/Commerce 反向依赖 (传递) : $A"
echo "  B. AI <-> Commerce 依赖 (传递)            : $B"
echo "  C. 直连跨上下文边                          : $C"
echo "  D. provider 内核不纯 (直连业务域)          : $KERNEL_D"
echo "  ------------------------------------------"
echo "  基线违规总数 (A+B+C+D)                     : $TOTAL"
echo "=========================================="

if [ "$A" -gt 0 ]; then
  echo ""
  echo "[A] IAM Core -> AI/Commerce 明细（最多 60 行，含代表性目标）："
  awk -F'\t' '$1=="A"{print "  "$2}' "$TMPD/result.txt"
fi
if [ "$B" -gt 0 ]; then
  echo ""
  echo "[B] AI <-> Commerce 明细（最多 60 行）："
  awk -F'\t' '$1=="B"{print "  "$2}' "$TMPD/result.txt"
fi
if [ "$C" -gt 0 ]; then
  echo ""
  echo "[C] 直连边明细："
  printf '%s' "$DIRECT_ROWS"
fi
if [ "$KERNEL_D" -gt 0 ]; then
  echo ""
  echo "[D] provider 内核直连业务域明细（domain/payments 例外不算）："
  printf '%s' "$KERNEL_ROWS"
fi

echo ""
echo "提示：本脚本默认只报告（report 模式，exit 0）。加 --strict 时违规即 exit 1。"
if [ "$STRICT" -eq 1 ] && [ "$TOTAL" -gt 0 ]; then
  exit 1
fi
exit 0
