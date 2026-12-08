import { describe, expect, it, vi } from "vitest";
import { useState } from "react";
import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { App, Form } from "antd";
import { BasicTab, MAX_APPLICATION_LEGAL_TEXT_LENGTH } from "./BasicTab";
import { UiCustomizationTab } from "./UiCustomizationTab";
import { UI_CUSTOMIZATION_FIELDS } from "../application-payload";

vi.mock("react-i18next", () => ({
  // 预览帧要 <Trans>，登录预览面板要读 i18n.language，桩件必须一并给出。
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: "zh-CN", changeLanguage: () => Promise.resolve() },
  }),
  Trans: ({ i18nKey }: { i18nKey: string }) => <span>{i18nKey}</span>,
}));

/** 从「界面定制」搬到「访问入口」的字段标签键；出现位置是本次重构的契约。 */
const RELOCATED_LABELS = [
  "application.logoutUrl",
  "application.logoutRedirectUrl",
  "application.frontchannelLogoutUri",
  "application.frontchannelLogoutSessionRequired",
  "application.backchannelLogoutUri",
  "application.termsOfUse",
  "application.privacyPolicy",
  "application.forgetUrl",
  "application.affiliationUrl",
  "application.promptUrl",
];

function renderBasicTab() {
  function Harness() {
    const [form] = Form.useForm();
    return (
      <App>
        <Form form={form}>
          <BasicTab
            form={form}
            isNew={false}
            existingApplicationSlugs={new Set<string>()}
            isSlugValidationLoading={false}
            appName="lims"
            organizationSlug="built-in"
          />
        </Form>
      </App>
    );
  }
  return render(<Harness />);
}

function renderUiCustomizationTab() {
  function Harness() {
    const [form] = Form.useForm();
    // 登录预览复用真实页的验证码链路（useCaptchaFlow → react-query），
    // 因此宿主必须提供 QueryClient；预览未传 id，查询全程 disabled，不发请求。
    const [queryClient] = useState(() => new QueryClient());
    return (
      <App>
        <QueryClientProvider client={queryClient}>
          <Form form={form}>
            <UiCustomizationTab
              form={form}
              entityKey="app-1"
              onResetToSaved={() => {}}
              onResetToDefaults={() => {}}
              onProgrammaticChange={() => {}}
            />
          </Form>
        </QueryClientProvider>
      </App>
    );
  }
  return render(<Harness />);
}

describe("访问入口 URL 字段的归属", () => {
  it.each(RELOCATED_LABELS)("%s 在访问入口分区渲染", (label) => {
    renderBasicTab();
    expect(screen.getByText(label)).toBeInTheDocument();
  });

  it.each(RELOCATED_LABELS)("%s 不再出现在界面定制", (label) => {
    renderUiCustomizationTab();
    expect(screen.queryByText(label)).toBeNull();
  });

  it("界面定制不再重复展示登录/注册地址文本", () => {
    renderUiCustomizationTab();
    expect(screen.queryByText("application.navPolicyUrls")).toBeNull();
    expect(screen.queryByText("application.customUrlsSection")).toBeNull();
  });

  it("无运行期消费点的字段带上不生效标注", () => {
    renderBasicTab();
    expect(screen.getAllByText("application.accessUrl.runtimeNoopHint").length).toBe(2);
    expect(screen.getByText("application.accessUrl.recordOnlyHint")).toBeInTheDocument();
  });

  it.each(["termsOfUse", "privacyPolicy"])(
    "%s 使用可容纳真实协议正文的多行输入并声明 100000 字符上限",
    (field) => {
      renderBasicTab();
      const input = document.querySelector(`textarea#${field}`);
      expect(input).not.toBeNull();
      expect(input).toHaveAttribute("maxlength", String(MAX_APPLICATION_LEGAL_TEXT_LENGTH));
      expect(input).toHaveAttribute("rows", "4");
    },
  );
});

/** FE-B-17：品牌三项（Logo/图标/标题）从「访问入口」搬到「界面定制 · 应用品牌」。 */
const BRAND_LABELS = ["application.logoUrl", "application.favicon", "application.title"];

describe("应用品牌字段的归属", () => {
  it.each(BRAND_LABELS)("%s 在界面定制渲染", (label) => {
    renderUiCustomizationTab();
    expect(screen.getByText(label)).toBeInTheDocument();
  });

  it("界面定制以独立分区承载品牌", () => {
    renderUiCustomizationTab();
    expect(screen.getByText("application.brandSection")).toBeInTheDocument();
  });

  it.each(BRAND_LABELS)("%s 不再出现在访问入口", (label) => {
    renderBasicTab();
    expect(screen.queryByText(label)).toBeNull();
  });

  it("品牌字段登记进界面定制字段组（撤销/重做与重置默认覆盖到）", () => {
    expect(UI_CUSTOMIZATION_FIELDS).toEqual(expect.arrayContaining(["logo", "favicon", "title"]));
  });
});
