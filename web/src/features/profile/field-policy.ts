import type { AccountItemsMap } from "@/features/account-items/useAccountItems";
import { isFieldDisabled, isFieldVisible } from "@/features/account-items/useAccountItems";

/**
 * 资料字段可写性三层策略（DES-014 §4.2）。
 *
 * 顺序不可交换：
 *   1. 路径策略 —— 自助/管理面允许写的字段集合；
 *   2. 组织账户项 —— `modifyRule`（Immutable/Admin）与 `viewRule`；
 *   3. 业务状态 —— 实名已认证、账号停用、整页只读。
 *
 * 三层都允许写才可编辑；任一不满足即只读，并给出可展示的原因。
 */
export type ProfileFieldPolicyReason =
  | "permission"
  | "policy"
  | "verified"
  | "suspended"
  | "readonly";

export type ProfileFieldPolicy = {
  visible: boolean;
  editable: boolean;
  reason?: ProfileFieldPolicyReason;
};

export type ProfileViewerMode = "self" | "admin";

export type ProfilePolicyContext = {
  mode: ProfileViewerMode;
  /** 组织账户项规则；读取失败时必须整体只读（策略不可得）。 */
  accountItems?: AccountItemsMap;
  accountItemsError?: boolean;
  /** 管理面缺少 users:write 等写权限。 */
  readOnly?: boolean;
  /** 账号已停用：全部资料只读。 */
  suspended?: boolean;
  /** 实名已认证后锁定的字段名（DES-014 §4.2 第三层）。 */
  lockedByVerification?: readonly string[];
};

/**
 * 自助侧永不进行编辑的字段：联系方式必须走验证码绑定流程，资料表单提交
 * 这两个键会被服务端严格解码直接 400（DES-014 §4.3）。
 */
const SELF_READONLY_FIELDS = new Set(["email", "phone"]);

export function resolveProfileFieldPolicy(
  fieldName: string,
  context: ProfilePolicyContext,
): ProfileFieldPolicy {
  // 策略不可得 → 全部只读，绝不放开编辑。
  if (context.accountItemsError) {
    return { visible: true, editable: false, reason: "policy" };
  }
  if (context.accountItems && !isFieldVisible(context.accountItems, fieldName)) {
    return { visible: false, editable: false };
  }
  if (context.mode === "self" && SELF_READONLY_FIELDS.has(fieldName)) {
    return { visible: true, editable: false, reason: "permission" };
  }
  if (context.readOnly) {
    return { visible: true, editable: false, reason: "readonly" };
  }
  if (context.suspended) {
    return { visible: true, editable: false, reason: "suspended" };
  }
  if (context.lockedByVerification?.includes(fieldName)) {
    return { visible: true, editable: false, reason: "verified" };
  }
  if (context.accountItems && isFieldDisabled(context.accountItems, fieldName)) {
    return { visible: true, editable: false, reason: "policy" };
  }
  return { visible: true, editable: true };
}

/** 供两页共用的策略解析器：`policy(name)` 即可直接喂给表单控件。 */
export function createProfilePolicyResolver(context: ProfilePolicyContext) {
  return (fieldName: string): ProfileFieldPolicy => resolveProfileFieldPolicy(fieldName, context);
}
