import { Button, Checkbox, Form, Input, Modal, Space, Table, Tag } from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import type { EraseScope, ReviewErasureInput } from "@/shared/api/privacy";

type EraseReviewModalProps = {
  open: boolean;
  submitting: boolean;
  result: EraseScope | null;
  onCancel: () => void;
  onSubmit: (input: ReviewErasureInput) => void;
};

type FormValues = ReviewErasureInput;

/**
 * Erasure double-track adjudication (擦除双轨复核).
 *
 * Operators declare two tracks:
 *  - `targets`: data categories/ids that CAN be erased;
 *  - `retentions`: categories retained under a legal basis, optionally blocking.
 * The response renders the adjudicated scope returned by the backend.
 */
export function EraseReviewModal({
  open,
  submitting,
  result,
  onCancel,
  onSubmit,
}: EraseReviewModalProps) {
  const { t } = useTranslation("common");
  const [form] = Form.useForm<FormValues>();

  useEffect(() => {
    if (open) {
      form.resetFields();
      form.setFieldsValue({
        targets: [{ category: "", targetId: "" }],
        retentions: [{ category: "", legalBasis: "", blocks: false }],
      });
    }
  }, [open, form]);

  return (
    <Modal
      title={t("privacy.eraseReview.title")}
      open={open}
      width={760}
      confirmLoading={submitting}
      okText={t("privacy.eraseReview.submit")}
      cancelText={t("privacy.actions.close")}
      onCancel={onCancel}
      destroyOnHidden
      footer={result ? null : undefined}
      onOk={() => {
        form
          .validateFields()
          .then((values) =>
            onSubmit({
              targets: (values.targets ?? []).filter((item) => item.category.trim() !== ""),
              retentions: (values.retentions ?? []).filter((item) => item.category.trim() !== ""),
            }),
          )
          .catch(() => undefined);
      }}
    >
      {result ? (
        <div className="privacy-erase-result">
          <h4>{t("privacy.eraseReview.eraseTrack")}</h4>
          <Table
            size="small"
            rowKey={(row) => `${row.category}:${row.targetId}`}
            pagination={false}
            dataSource={result.erase}
            locale={{ emptyText: t("privacy.eraseReview.emptyErase") }}
            columns={[
              { title: t("privacy.eraseReview.category"), dataIndex: "category" },
              { title: t("privacy.eraseReview.targetId"), dataIndex: "targetId" },
            ]}
          />
          <h4 className="privacy-erase-retain-title">{t("privacy.eraseReview.retainTrack")}</h4>
          <Table
            size="small"
            rowKey={(row) => `${row.category}:${row.legalBasis}`}
            pagination={false}
            dataSource={result.retain}
            locale={{ emptyText: t("privacy.eraseReview.emptyRetain") }}
            columns={[
              { title: t("privacy.eraseReview.category"), dataIndex: "category" },
              { title: t("privacy.eraseReview.legalBasis"), dataIndex: "legalBasis" },
              {
                title: t("privacy.eraseReview.blocks"),
                dataIndex: "blocks",
                width: 90,
                render: (blocks: boolean) => (
                  <Tag color={blocks ? "red" : "default"}>
                    {blocks
                      ? t("privacy.eraseReview.blocking")
                      : t("privacy.eraseReview.nonBlocking")}
                  </Tag>
                ),
              },
            ]}
          />
          <div className="privacy-erase-result-footer">
            <Button type="primary" onClick={onCancel}>
              {t("privacy.actions.close")}
            </Button>
          </div>
        </div>
      ) : (
        <Form<FormValues> form={form} layout="vertical">
          <h4>{t("privacy.eraseReview.eraseTrack")}</h4>
          <Form.List name="targets">
            {(fields, { add, remove }) => (
              <div className="privacy-erase-rows">
                {fields.map((field) => (
                  <Space key={field.key} align="baseline" className="privacy-erase-row">
                    <Form.Item
                      {...field}
                      name={[field.name, "category"]}
                      rules={[{ required: true, whitespace: true }]}
                    >
                      <Input placeholder={t("privacy.eraseReview.category")} />
                    </Form.Item>
                    <Form.Item
                      {...field}
                      name={[field.name, "targetId"]}
                      rules={[{ required: true, whitespace: true }]}
                    >
                      <Input placeholder={t("privacy.eraseReview.targetId")} />
                    </Form.Item>
                    <Button
                      aria-label={t("privacy.eraseReview.removeTarget")}
                      icon={<DeleteOutlined />}
                      onClick={() => remove(field.name)}
                    />
                  </Space>
                ))}
                <Button
                  type="dashed"
                  icon={<PlusOutlined />}
                  onClick={() => add({ category: "", targetId: "" })}
                >
                  {t("privacy.eraseReview.addTarget")}
                </Button>
              </div>
            )}
          </Form.List>

          <h4 className="privacy-erase-retain-title">{t("privacy.eraseReview.retainTrack")}</h4>
          <Form.List name="retentions">
            {(fields, { add, remove }) => (
              <div className="privacy-erase-rows">
                {fields.map((field) => (
                  <Space key={field.key} align="baseline" className="privacy-erase-row">
                    <Form.Item
                      {...field}
                      name={[field.name, "category"]}
                      rules={[{ required: true, whitespace: true }]}
                    >
                      <Input placeholder={t("privacy.eraseReview.category")} />
                    </Form.Item>
                    <Form.Item
                      {...field}
                      name={[field.name, "legalBasis"]}
                      rules={[{ required: true, whitespace: true }]}
                    >
                      <Input placeholder={t("privacy.eraseReview.legalBasis")} />
                    </Form.Item>
                    <Form.Item {...field} name={[field.name, "blocks"]} valuePropName="checked">
                      <Checkbox>{t("privacy.eraseReview.blocks")}</Checkbox>
                    </Form.Item>
                    <Button
                      aria-label={t("privacy.eraseReview.removeRetention")}
                      icon={<DeleteOutlined />}
                      onClick={() => remove(field.name)}
                    />
                  </Space>
                ))}
                <Button
                  type="dashed"
                  icon={<PlusOutlined />}
                  onClick={() => add({ category: "", legalBasis: "", blocks: false })}
                >
                  {t("privacy.eraseReview.addRetention")}
                </Button>
              </div>
            )}
          </Form.List>
        </Form>
      )}
    </Modal>
  );
}
