/**
 * 资料 412 冲突的字段级呈现（DES-014 §8.3 / Q-PROFILE-03）。
 *
 * 服务端只回传 `currentRevision`，不告诉客户端「谁改了什么」。要给出「被他人
 * 修改的字段」清单，唯一可靠的来源是把用户打开表单时的基线快照，与 412 后重新
 * 拉取的最新快照逐字段比对：两者不同即为他人（或其他标签页）写入的值。
 *
 * 清单本身仍来自字段描述符（基本资料 + 扩展资料），不新增第二份字段表。
 */

import { PROFILE_BASIC_FIELDS, PROFILE_EXTENDED_FIELDS } from "./profile-fields";

/** 参与冲突比对的最小快照；`UserDetail` 结构上是它的超集。 */
export type ProfileConflictSnapshot = {
  displayName?: string | null;
  email?: string | null;
  phone?: string | null;
  profile?: Record<string, unknown> | null;
};

type ConflictField = { name: string; labelKey: string; namespace: "resource" | "common" };

const CORE_FIELDS: readonly ConflictField[] = [
  { name: "displayName", labelKey: "user.displayName", namespace: "resource" },
  { name: "email", labelKey: "user.email", namespace: "resource" },
  { name: "phone", labelKey: "user.phone", namespace: "resource" },
];

const CONFLICT_FIELDS: readonly ConflictField[] = (() => {
  const seen = new Set<string>();
  const fields: ConflictField[] = [];
  // 基本资料（显示名/名/姓/性别/生日/语言）与扩展资料都要参与比对：412 的字段
  // 清单不能因为分组调整而漏掉基本资料；显示名同时出现在核心列里，按首次出现
  // 去重，保留 `user.displayName` 这一既有标签键。
  for (const field of [
    ...CORE_FIELDS,
    ...[...PROFILE_BASIC_FIELDS, ...PROFILE_EXTENDED_FIELDS].map((descriptor) => ({
      name: descriptor.name,
      labelKey: descriptor.labelKey,
      namespace: descriptor.labelNamespace ?? "resource",
    })),
  ]) {
    if (seen.has(field.name)) continue;
    seen.add(field.name);
    fields.push(field);
  }
  return fields;
})();

function readField(snapshot: ProfileConflictSnapshot, name: string): string {
  const direct = (snapshot as Record<string, unknown>)[name];
  if (direct !== undefined && direct !== null) return String(direct);
  const profile = snapshot.profile ?? {};
  const projected = profile[name];
  if (projected !== undefined && projected !== null) return String(projected);
  const properties = (profile.properties ?? {}) as Record<string, unknown>;
  const nested = properties[name];
  return nested === undefined || nested === null ? "" : String(nested);
}

/**
 * 返回基线快照之后被改动的字段（字段名 + 标签键 + 标签命名空间）。
 *
 * 调用方用 `t(\`${namespace}:${labelKey}\`)` 渲染标签，避免在 helper 里绑定 i18n。
 */
export function changedProfileFields(
  baseline: ProfileConflictSnapshot,
  current: ProfileConflictSnapshot,
): { name: string; labelKey: string; namespace: "resource" | "common" }[] {
  return CONFLICT_FIELDS.filter(
    (field) => readField(baseline, field.name) !== readField(current, field.name),
  );
}
