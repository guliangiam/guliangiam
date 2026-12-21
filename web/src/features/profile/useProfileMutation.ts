import { App } from "antd";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { FormInstance } from "antd";
import type { TFunction } from "i18next";
import { isHttpError } from "@/shared/api/http";
import { applyServerFieldErrors, buildServerFieldResolver } from "@/shared/lib/server-error";
import { changedProfileFields, type ProfileConflictSnapshot } from "./profile-conflict";
import { buildSelfProfilePatch } from "./profile-fields";

/**
 * 自助资料保存的唯一提交路径（DES-014 §6.1 `useProfileMutation`）。
 *
 * 账户中心此前把「构造补丁 → 提交 → 错误回填 → 缓存失效 → 跨标签广播 → 412 冲突
 * 呈现」写在页面里，任何一处漏改都会让两个入口产生不同的并发语义。这里收口为：
 *
 *  - 自助 DTO 只接受资料字段，email/phone 由 {@link buildSelfProfilePatch} 剔除；
 *  - `revision` 随请求回传（服务端缺失 428、过期 412），页面不得自行省略；
 *  - 412 一律「刷新到最新快照 + 列出被他人修改的字段 + 重置表单」，不静默覆盖；
 *  - 其余错误按字段回填到本次涉及的每张表单，再给一条汇总提示。
 *
 * 管理面的 `PUT /users/{id}/profile` 仍由用户详情页的多分区 dispatcher 承载：它要与
 * users/collections/credentials 串行提交并记账 revision 跳变，无法复用本钩子；
 * 可共享的纯函数部分（请求体装配、revision 步进、412 差异字段）在
 * `web/src/pages/users/managed-profile.ts`，两处语义一致（边界见 DES-014 §6.1）。
 */
export type UseProfileMutationOptions<TValues extends Record<string, unknown>, TData> = {
  /** 会话主体 id；未加载完成时提交直接失败，避免发出无主体请求。 */
  userId?: string;
  /** 打开表单时的 users.revision；原样回传，不做本地自增。 */
  revision?: number;
  /** 实际发请求（自助面为 `updateOwnProfile`）。 */
  submit: (payload: Record<string, unknown>) => Promise<TData>;
  /** 参与字段级错误回填的表单；主表单在 412 后重置。 */
  forms: FormInstance[];
  primaryForm: FormInstance;
  /** `["user", userId]`：412 后从这里读最新快照。 */
  queryKey: readonly unknown[];
  /** 打开表单时的基线快照，用于计算「被他人修改的字段」。 */
  baseline: () => ProfileConflictSnapshot | undefined;
  /** 刷新资料相关缓存（含会话与账户上下文）。 */
  refresh: () => Promise<unknown>;
  /** 成功后的页面副作用（消息、脏值清理、跨标签广播）。 */
  onSaved: (values: TValues, data: TData) => void | Promise<void>;
  notLoadedMessage: string;
  failedMessage: (error: unknown) => string;
  conflictCopy: {
    conflict: string;
    conflictWithFields: (fields: string) => string;
  };
  /** 冲突字段的可读名（按各自命名空间取文案）。 */
  translateField: (field: { labelKey: string; namespace: "resource" | "common" }) => string;
  /** 字段级校验错误的文案函数（保持与页面既有命名空间一致）。 */
  fieldErrorTranslate: TFunction;
};

export function useProfileMutation<
  TValues extends Record<string, unknown> = Record<string, unknown>,
  TData = unknown,
>(options: UseProfileMutationOptions<TValues, TData>) {
  const queryClient = useQueryClient();
  const { message } = App.useApp();
  const {
    userId,
    revision,
    submit,
    forms,
    primaryForm,
    queryKey,
    baseline,
    refresh,
    onSaved,
    notLoadedMessage,
    failedMessage,
    conflictCopy,
    translateField,
    fieldErrorTranslate,
  } = options;

  return useMutation({
    mutationFn: async (values: TValues) => {
      if (!userId) throw new Error(notLoadedMessage);
      // 部分合并语义：只提交本段表单字段，服务端保留其余字段。
      // revision 必填（DES-014 Q-PROFILE-03）：缺失服务端 428，过期 412。
      return submit({ ...buildSelfProfilePatch(values), revision });
    },
    onSuccess: async (data, values) => {
      await onSaved(values, data);
    },
    onError: async (error) => {
      // 412 = 打开表单后有人（或其他标签页）改过资料。不静默覆盖：先刷新到最新
      // 快照，再把「被他人修改的字段」按名称列给用户，并让表单回到只读回显态。
      if (isHttpError(error) && error.status === 412) {
        const baselineSnapshot = baseline();
        await refresh();
        const fresh = queryClient.getQueryData<ProfileConflictSnapshot>(queryKey);
        const labels = (
          baselineSnapshot && fresh ? changedProfileFields(baselineSnapshot, fresh) : []
        )
          .map(translateField)
          .join(", ");
        primaryForm.resetFields();
        message.warning(labels ? conflictCopy.conflictWithFields(labels) : conflictCopy.conflict);
        return;
      }

      if (isHttpError(error)) {
        // 同一 mutation 可能服务于多张表单；字段名互不重叠，解析器只会标红各自
        // 已注册的字段。
        for (const form of forms) {
          applyServerFieldErrors(form, error, buildServerFieldResolver(form), fieldErrorTranslate);
        }
      }
      message.error(failedMessage(error));
    },
  });
}
