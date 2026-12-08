import "./GlForm.css";

import React, { useCallback, useState } from "react";
import { Form, Card, Space, Button, Spin, Alert, Modal } from "antd";
import type { FormInstance } from "antd";
import { useTranslation } from "react-i18next";
import { useGlDraft } from "../../hooks/useGlDraft";

export interface GlEditShellProps {
  draftKey?: string;
  entityId?: string;
  route?: string;
  enableDraft?: boolean;
  form: FormInstance;
  onSave: () => Promise<void> | void;
  onCancel: () => void;
  title?: React.ReactNode;
  extra?: React.ReactNode;
  loading?: boolean;
  children: React.ReactNode;
}

export const GlEditShell: React.FC<GlEditShellProps> = ({
  draftKey,
  entityId,
  route,
  enableDraft = true,
  form,
  onSave,
  onCancel,
  title,
  extra,
  loading = false,
  children,
}) => {
  const { t } = useTranslation("common");
  const [touched, setTouched] = useState(false);
  const { dirty, hasDraft, clearDraft, bindValuesChange } = useGlDraft(form, {
    draftKey,
    route,
    entityId,
    enable: enableDraft,
  });

  const handleValuesChange = useCallback(
    (_changed: unknown, allValues: Record<string, unknown>) => {
      setTouched(true);
      bindValuesChange(_changed, allValues);
    },
    [bindValuesChange],
  );

  React.useEffect(() => {
    if (!dirty) return;
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", handler);
    return () => window.removeEventListener("beforeunload", handler);
  }, [dirty]);

  const handleSave = useCallback(async () => {
    await onSave();
    clearDraft();
    setTouched(false);
  }, [onSave, clearDraft]);

  const handleCancel = useCallback(() => {
    if (dirty) {
      Modal.confirm({
        title: t("discardChangesTitle", "放弃未保存的修改？"),
        content: t("discardChangesContent", "草稿已自动保存到本地，下次进入时可恢复。"),
        okText: t("discard", "放弃"),
        cancelText: t("stay", "留下继续编辑"),
        okButtonProps: { danger: true },
        onOk: () => {
          clearDraft();
          setTouched(false);
          onCancel();
        },
      });
    } else {
      onCancel();
    }
  }, [dirty, onCancel, t, clearDraft]);

  return (
    <div className="gl-edit-shell">
      <Card
        className="gl-edit-shell__card"
        title={title}
        extra={
          <Space>
            {hasDraft && (
              <Alert
                type="info"
                title={t("autoSavedDraft", "草稿已自动保存")}
                showIcon
                style={{ paddingInline: 8 }}
              />
            )}
            {extra}
          </Space>
        }
      >
        <Spin spinning={loading}>
          <Form form={form} layout="vertical" onValuesChange={handleValuesChange}>
            {children}
          </Form>
        </Spin>
      </Card>

      <div className="gl-edit-shell__action-bar">
        <Space>
          <Button onClick={handleCancel} disabled={loading}>
            {t("cancel", "取消")}
          </Button>
          <Button type="primary" onClick={handleSave} loading={loading} disabled={!touched}>
            {t("save", "保存")}
            {dirty && <span className="gl-edit-shell__dirty-dot" aria-hidden />}
          </Button>
        </Space>
      </div>
    </div>
  );
};
