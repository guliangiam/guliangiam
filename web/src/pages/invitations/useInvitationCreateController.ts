import { useEffect } from "react";
import { App, Form } from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { createInvitation } from "@/shared/api/iam/invitation";
import { queryKeys } from "@/shared/api/query-keys";
import { getGroupOptions } from "@/shared/api/iam/group";
import { getRoleOptions } from "@/shared/api/iam/role";
import { useSessionStore } from "@/features/session/session-store";
import { localizedError } from "@/shared/lib/server-error";

export type InvitationFormValues = {
  organizationId: string;
  emails: string;
  roleIds?: string[];
  groupIds?: string[];
  invitedBy?: string;
  validDays?: number;
};

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/** 邀请人必须属于目标组织；平台管理员跨组织邀请时不能默认写入本会话用户。 */
export function resolveDefaultInvitedBy(
  accountUserId: string | null | undefined,
  targetOrganizationId: string | null | undefined,
  sessionOrganizationId: string | null | undefined,
): string {
  return accountUserId && (!targetOrganizationId || targetOrganizationId === sessionOrganizationId)
    ? accountUserId
    : "";
}

/** 解析批量邮箱输入：按行/逗号/分号/空白拆分并去重。 */
export function parseBatchEmails(raw: string): string[] {
  const seen = new Set<string>();
  for (const token of raw.split(/[\n,;、\s]+/)) {
    const email = token.trim().toLowerCase();
    if (email) seen.add(email);
  }
  return Array.from(seen);
}

export function useInvitationCreateController() {
  const { message } = App.useApp();
  const { t: tc } = useTranslation("common");
  const { t: tr } = useTranslation("resource");
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const account = useSessionStore((state) => state.account);
  const sessionOrganizationId = useSessionStore((state) => state.organization?.id);
  const [form] = Form.useForm<InvitationFormValues>();

  const organizationId = Form.useWatch("organizationId", form);
  const defaultInvitedBy = resolveDefaultInvitedBy(
    account?.id,
    organizationId,
    sessionOrganizationId,
  );

  // 邀请人默认当前登录用户（invited_by 是 uuid 列，必须用用户 ID 而非用户名）、有效期默认 7 天。
  useEffect(() => {
    form.setFieldsValue({
      invitedBy: form.getFieldValue("invitedBy") ?? defaultInvitedBy,
      validDays: form.getFieldValue("validDays") ?? 7,
    });
  }, [defaultInvitedBy, form]);

  const { data: roleOptions = [] } = useQuery({
    queryKey: queryKeys.roles.options(organizationId),
    queryFn: () => getRoleOptions(organizationId),
    enabled: Boolean(organizationId),
  });
  const { data: groupOptions = [] } = useQuery({
    queryKey: ["group-options", organizationId],
    queryFn: () => getGroupOptions(organizationId),
    enabled: Boolean(organizationId),
  });

  // 角色/组/邀请人都是组织内绑定：切组织必须重置，否则携旧组织 ID 提交必 422/404。
  const handleOrganizationChange = (nextOrganizationId?: string) => {
    form.setFieldsValue({
      roleIds: [],
      groupIds: [],
      // 跨组织时当前账号不是目标组织成员；清空默认邀请人，可改选目标组织用户。
      invitedBy: resolveDefaultInvitedBy(
        account?.id,
        nextOrganizationId ?? organizationId,
        sessionOrganizationId,
      ),
    });
  };

  const mutation = useMutation({
    mutationFn: async (values: InvitationFormValues) => {
      const emails = parseBatchEmails(values.emails);
      let succeeded = 0;
      const failures: Array<{ email: string; reason: string }> = [];
      // 批量生成：前端循环 POST，不新增后端端点。保留每个失败邮箱的本地化原因，
      // 避免部分成功后只剩数量而无法判断哪些地址需要修正或重试。
      for (const email of emails) {
        try {
          await createInvitation({
            organizationId: values.organizationId,
            email,
            roleIds: values.roleIds,
            groupIds: values.groupIds,
            invitedBy: values.invitedBy,
            validDays: values.validDays,
          });
          succeeded += 1;
        } catch (error) {
          failures.push({
            email,
            reason: localizedError(error, tc, "serverError.internal"),
          });
        }
      }
      return { succeeded, failures };
    },
    onSuccess: async ({ succeeded, failures }) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.invitations.all });
      if (failures.length > 0) {
        // 已成功的地址必须从草稿移除；失败地址原样保留。此时绝不导航或清空草稿，
        // 否则用户无法只重试失败项，也无法修正其中的无效邮箱。
        form.setFieldValue("emails", failures.map((failure) => failure.email).join("\n"));
        const detail = failures
          .map((failure) => `${failure.email}: ${failure.reason}`)
          .join("\n");
        if (succeeded === 0) {
          message.error({
            content: `${tr("invitation.batchFailedEmails", { emails: failures.map((failure) => failure.email).join(", ") })}\n${detail}`,
          });
          return;
        }
        message.warning({
          content: `${tr("invitation.batchPartial", { success: succeeded, failed: failures.length })}\n${detail}`,
        });
        return;
      }
      message.success(
        succeeded > 1
          ? tr("invitation.batchSuccess", { count: succeeded })
          : tr("invitation.created"),
      );
      navigate("/invitations");
    },
  });

  return {
    form,
    tc,
    tr,
    navigate,
    mutation,
    roleOptions,
    groupOptions,
    handleOrganizationChange,
    defaultInvitedBy,
    defaultInvitedByLabel: account?.displayName || account?.name || "",
    EMAIL_PATTERN,
  };
}
