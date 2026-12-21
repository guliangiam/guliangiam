/**
 * 管理面资料阶段的共享实现（DES-014 §6.1 / §6.2）。
 *
 * 用户详情页的页头保存是一个跨端点串行 dispatcher（users → profile →
 * collections → credentials）。React Hook 不能嵌套进另一个 mutationFn，因此管理面
 * 无法像账户中心那样直接复用 `useProfileMutation`；可共享的是其中与 UI 无关的
 * 三件事，集中放在本模块，供 dispatcher 调用并由单测锁定：
 *
 *   - `PUT /users/{id}/profile` 的请求体装配（全量 profile + 乐观锁 revision）；
 *   - 串行阶段的 revision 步进判定（profile/credentials 期望 +1，collections 期望 +0）；
 *   - 412 冲突时「被他人修改的字段」呈现（字段清单来自共享描述符）。
 *
 * 412 语义与改造前完全一致：刷新到最新快照、列出差异字段、不静默覆盖本地编辑。
 */
import type { UserDetail } from "@/shared/api/iam/user";
import { HttpError } from "@/shared/api/http";
import { changedProfileFields } from "@/features/profile/profile-conflict";
import { buildUserSettingsPayload } from "./user-detail-payload";
import type { ProfileFormValues } from "./tabs/types";

/** 页头保存可能触达的接口阶段；顺序即提交顺序（profile 自增 revision，必须排在 users 之后）。 */
export type SaveStage = "users" | "profile" | "collections" | "credentials";

/** 串行保存中至少一个较早阶段已成功，后续阶段失败，需要刷新已落库部分。 */
export class UserRevisionJumpError extends HttpError {
  constructor(message: string) {
    super(412, undefined, message);
    this.name = "UserRevisionJumpError";
  }
}

/**
 * 串行阶段的 revision 必须落在预期步进上：任何跳变都说明有另一个写者推进了聚合，
 * 后续阶段不能再拿旧前提继续写。
 */
export function isManagedRevisionStep(
  previousRevision: number,
  nextRevision: number,
  expectedIncrement: 0 | 1,
): boolean {
  return nextRevision === previousRevision + expectedIncrement;
}

/** `PUT /users/{id}/profile` 请求体：全量 profile + 当前 write revision。 */
export function buildManagedProfileRequest(
  values: ProfileFormValues,
  customProperties: NonNullable<ProfileFormValues["properties"]>,
  revision: number,
): Record<string, unknown> {
  return {
    ...buildUserSettingsPayload(values, customProperties),
    // revision=0 表示「尚未拿到可信前提」，按既有语义省略（服务端视为无条件更新）。
    revision: revision || undefined,
  };
}

/** 412 冲突字段的可读名；空串表示未检测到差异（例如刷新失败）。 */
export function managedProfileConflictLabels(
  baseline: UserDetail | undefined,
  fresh: UserDetail | undefined,
  translateField: (field: { labelKey: string; namespace: "resource" | "common" }) => string,
): string {
  if (!baseline || !fresh) return "";
  return changedProfileFields(baseline, fresh).map(translateField).join(", ");
}

/**
 * 资料阶段的一次写入：装配请求体 → 发请求 → 校验 revision 步进。
 *
 * 只负责「一个阶段」；`users`/`collections`/`credentials` 仍由页面 dispatcher
 * 按同一规则处理，因此本函数不持有 React 状态，可直接单测。
 */
export async function runManagedProfileStage({
  values,
  customProperties,
  revision,
  write,
}: {
  values: ProfileFormValues;
  customProperties: NonNullable<ProfileFormValues["properties"]>;
  revision: number;
  write: (payload: Record<string, unknown>) => Promise<number | undefined>;
}): Promise<number> {
  const payload = buildManagedProfileRequest(values, customProperties, revision);
  const nextRevision = await write(payload);
  // 服务端未回传 revision 时保持原前提，与改造前一致。
  if (nextRevision === undefined) return revision;
  if (!isManagedRevisionStep(revision, nextRevision, 1)) {
    throw new UserRevisionJumpError("user revision jumped after profile update");
  }
  return nextRevision;
}
