import { Form, Input, Modal, Select } from "antd";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import type { CreateDsarInput } from "@/shared/api/privacy";
import {
  DSAR_REQUEST_TYPES,
  DSAR_SUBJECT_TYPES,
  dsarSubjectLabelKey,
  dsarTypeLabelKey,
} from "./dsar-model";

type FormValues = CreateDsarInput;

type DsarCreateModalProps = {
  open: boolean;
  submitting: boolean;
  onCancel: () => void;
  onSubmit: (input: CreateDsarInput) => void;
};

/** Create-DSAR dialog: subject type + subject id + request type (all required). */
export function DsarCreateModal({ open, submitting, onCancel, onSubmit }: DsarCreateModalProps) {
  const { t } = useTranslation("common");
  const [form] = Form.useForm<FormValues>();

  useEffect(() => {
    if (open) {
      form.resetFields();
      form.setFieldsValue({ subjectType: "user", requestType: "access", subjectId: "" });
    }
  }, [open, form]);

  return (
    <Modal
      title={t("privacy.create.title")}
      open={open}
      confirmLoading={submitting}
      okText={t("privacy.create.submit")}
      cancelText={t("privacy.actions.cancel")}
      onCancel={onCancel}
      destroyOnHidden
      onOk={() => {
        // Validation rejections are already rendered inline by the Form;
        // swallow them so they do not surface as unhandled promise rejections.
        form
          .validateFields()
          .then((values) => onSubmit(values))
          .catch(() => undefined);
      }}
    >
      <Form<FormValues>
        form={form}
        layout="vertical"
        initialValues={{ subjectType: "user", requestType: "access" }}
      >
        <Form.Item
          name="subjectType"
          label={t("privacy.create.subjectType")}
          rules={[{ required: true, message: t("privacy.validation.subjectTypeRequired") }]}
        >
          <Select
            options={DSAR_SUBJECT_TYPES.map((value) => ({
              value,
              label: t(dsarSubjectLabelKey(value)),
            }))}
          />
        </Form.Item>
        <Form.Item
          name="subjectId"
          label={t("privacy.create.subjectId")}
          rules={[
            {
              required: true,
              whitespace: true,
              message: t("privacy.validation.subjectIdRequired"),
            },
          ]}
        >
          <Input
            allowClear
            placeholder={t("privacy.create.subjectIdPlaceholder")}
            autoComplete="off"
          />
        </Form.Item>
        <Form.Item
          name="requestType"
          label={t("privacy.create.requestType")}
          rules={[{ required: true, message: t("privacy.validation.requestTypeRequired") }]}
        >
          <Select
            options={DSAR_REQUEST_TYPES.map((value) => ({
              value,
              label: t(dsarTypeLabelKey(value)),
            }))}
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}
