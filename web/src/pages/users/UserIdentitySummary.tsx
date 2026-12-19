import { Avatar, Button, Form, Space, Tag } from "antd";
import type { FormInstance } from "antd";
import { useTranslation } from "react-i18next";
import { FormSection } from "@/shared/ui/FormSection";
import { ImageCropUpload } from "@/shared/ui/ImageCropUpload";
import type { UserDetailFormValues } from "./tabs/types";

interface UserIdentitySummaryProps {
  form: FormInstance<UserDetailFormValues>;
  owner?: string;
  username?: string;
  displayName?: string;
  organizationName?: string;
  status?: string;
  /** 摘要上的「编辑」跳到基本资料分区（DES-014 §5.5）。 */
  onEdit: () => void;
}

/**
 * 用户详情·身份概览（DES-014 §5.1 第 1 行 / §5.5）。
 *
 * 只读摘要：头像、显示名、用户名、组织、状态徽标。它不占 Tab，也不重复渲染
 * 可编辑字段；头像上传是这里唯一的写入口（§5.4 约束 1：头像只出现一次），
 * 其余字段的编辑入口是摘要上的「编辑」，跳到 `?tab=profile`。
 */
export default function UserIdentitySummary({
  form,
  owner,
  username,
  displayName,
  organizationName,
  status,
  onEdit,
}: UserIdentitySummaryProps) {
  const { t } = useTranslation();
  const avatarUrl = Form.useWatch("avatarUrl", form) as string | undefined;
  const resolvedDisplayName = displayName || username || "N/A";

  return (
    <FormSection title={t("resource:user.identityOverviewSection")}>
      <Space align="center" size={16} wrap data-help-field="identity-overview">
        <Space orientation="vertical" size={4} align="center">
          <Avatar size={64} src={avatarUrl || undefined}>
            {resolvedDisplayName.slice(0, 1)}
          </Avatar>
          <ImageCropUpload
            value={avatarUrl}
            onChange={(url) => form.setFieldValue("avatarUrl", url)}
            tag="avatar"
            owner={owner}
            name={username}
            shape="circle"
            label={t("uploadPhoto")}
          />
        </Space>
        <Space orientation="vertical" size={4}>
          <Space size={8} wrap>
            <strong>{resolvedDisplayName}</strong>
            {status && (
              <Tag color={status === "active" ? "success" : "default"}>
                {status === "active"
                  ? t("resource:user.statusActive")
                  : t("resource:user.statusDisabled")}
              </Tag>
            )}
            <Button type="link" size="small" onClick={onEdit} data-help-field="identity-edit">
              {t("common:edit")}
            </Button>
          </Space>
          {username && (
            <span>
              {t("common:username")}: <span>{username}</span>
            </span>
          )}
          <span>
            {t("organization")}: <span>{organizationName ?? owner ?? "N/A"}</span>
          </span>
        </Space>
      </Space>
    </FormSection>
  );
}
