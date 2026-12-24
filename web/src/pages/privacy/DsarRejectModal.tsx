import { Alert, Form, Input, Modal } from "antd";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";

type DsarRejectModalProps = {
  open: boolean;
  submitting: boolean;
  onCancel: () => void;
  onSubmit: (reason: string) => void;
};

type FormValues = { reason: string };

/**
 * Rejection dialog. The backend returns 422 for a rejected DSAR without a
 * reason (`rejectionReason is required`), so the field is mandatory here and
 * the terminal-state consequence is called out before submission.
 */
export function DsarRejectModal({ open, submitting, onCancel, onSubmit }: DsarRejectModalProps) {
  const { t } = useTranslation("common");
  const [form] = Form.useForm<FormValues>();

  useEffect(() => {
    if (open) form.resetFields();
  }, [open, form]);

  return (
    <Modal
      title={t("privacy.reject.title")}
      open={open}
      confirmLoading={submitting}
      okText={t("privacy.reject.confirm")}
      okButtonProps={{ danger: true }}
      cancelText={t("privacy.actions.cancel")}
      onCancel={onCancel}
      destroyOnHidden
      onOk={() => {
        form
          .validateFields()
          .then((values) => onSubmit(values.reason))
          .catch(() => undefined);
      }}
    >
      <Alert
        type="warning"
        showIcon
        title={t("privacy.reject.terminalHint")}
        className="privacy-reject-alert"
      />
      <Form<FormValues> form={form} layout="vertical" className="privacy-reject-form">
        <Form.Item
          name="reason"
          label={t("privacy.reject.reason")}
          rules={[
            { required: true, whitespace: true, message: t("privacy.validation.reasonRequired") },
          ]}
        >
          <Input.TextArea
            rows={4}
            maxLength={1000}
            showCount
            placeholder={t("privacy.reject.reasonPlaceholder")}
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}
