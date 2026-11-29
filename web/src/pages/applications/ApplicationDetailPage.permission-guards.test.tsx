import { Form } from "antd";
import { render, screen } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createDefaultApplicationConfigFormValues } from "./application-payload";
import ApplicationDetailPage from "./ApplicationDetailPage";

const permissionState = vi.hoisted(() => ({
  actions: new Set<string>(),
  resources: new Set<string>(),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    isLoading: false,
    hasAction: (action: string) => permissionState.actions.has(action),
    hasResource: (resource: string) => permissionState.resources.has(resource),
  }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("./useApplicationDetailPageController", () => ({
  useApplicationDetailPageController: () => {
    const [configForm] = Form.useForm();
    configForm.setFieldsValue({
      ...createDefaultApplicationConfigFormValues("org-1"),
      slug: "existing-app",
      displayName: "Existing App",
    });

    return {
      applicationId: "app-1",
      isNew: false,
      sessionOrganizationId: "org-1",
      configForm,
      setOpenDeleteConfirm: () => undefined,
      detailQuery: { isLoading: false, isError: false },
      organizationsQuery: { data: [] },
      existingApplicationsQuery: { isLoading: false },
      detail: {
        id: "app-1",
        organizationId: "org-1",
        slug: "existing-app",
        displayName: "Existing App",
        status: "active",
        tokenEndpointAuthMethod: "none",
        redirectUris: ["https://client.example/callback"],
        grantTypes: ["authorization_code"],
        customScopes: [],
        providerItems: [],
        tags: [],
        disableSignin: false,
        enableSigninSession: true,
        createdAt: "2026-11-01T00:00:00Z",
        updatedAt: "2026-11-02T00:00:00Z",
        revision: 1,
      },
      createApplicationMutation: { isPending: false },
      applicationConfigMutation: { isPending: false },
      deleteApplicationMutation: { isPending: false, mutate: () => undefined },
      exportMutation: { isPending: false, mutate: () => undefined },
      orgNameMap: new Map([["org-1", "Example Organization"]]),
      providerOptions: [],
      existingApplicationSlugs: [],
      clientSecretExtra: null,
      clientSecretSet: false,
      existingClientCertificates: [],
      clientJwks: { kids: [] },
      groups: [],
      clientSecretReveal: null,
      isRotatingClientSecret: false,
      boundProviders: [],
      deleteDescription: "Delete Existing App",
      canConfirmDelete: true,
      handleSave: () => undefined,
      handleConfigFormChange: () => undefined,
      initializedEntityKey: "app-1",
      resetUiConfigToSaved: () => undefined,
      resetUiConfigToDefaults: () => undefined,
      handleRotateClientSecret: () => undefined,
      dismissClientSecretReveal: () => undefined,
      formatTokenEndpointAuthMethod: () => "None",
    };
  },
}));

vi.mock("@/features/section-nav/SectionNavShell", () => ({
  SectionNavShell: ({ children }: { children: ReactNode }) => <>{children}</>,
}));

vi.mock("./tabs/BasicTab", () => ({ BasicTab: () => <div>Basic configuration</div> }));
vi.mock("./tabs/AuthenticationTab", () => ({
  AuthenticationTab: () => <div>Authentication configuration</div>,
}));
vi.mock("./tabs/OidcOAuthTab", () => ({
  OidcOAuthTab: () => <div>OIDC configuration</div>,
}));
vi.mock("./tabs/SamlTab", () => ({ SamlTab: () => <div>SAML configuration</div> }));
vi.mock("./tabs/ProvidersTab", () => ({ ProvidersTab: () => <div>Provider configuration</div> }));
vi.mock("./tabs/UiCustomizationTab", () => ({
  UiCustomizationTab: () => <div>UI customization</div>,
}));
vi.mock("./tabs/SecurityTab", () => ({ SecurityTab: () => <div>Security configuration</div> }));
vi.mock("./tabs/ReverseProxyTab", () => ({
  ReverseProxyTab: () => <div>Reverse proxy configuration</div>,
}));
vi.mock("./tabs/CustomScopesTab", () => ({
  default: () => <div>Custom scopes configuration</div>,
}));

function renderDetailDirectLink() {
  const router = createMemoryRouter(
    [{ path: "/applications/:applicationId", element: <ApplicationDetailPage /> }],
    {
      initialEntries: ["/applications/app-1"],
    },
  );
  return render(<RouterProvider router={router} />);
}

describe("ApplicationDetailPage submit permission", () => {
  beforeEach(() => {
    permissionState.actions.clear();
    permissionState.resources.clear();
    permissionState.actions.add("app:read");
    permissionState.resources.add("applications");
    localStorage.clear();
  });

  it("keeps the direct-link detail readable without a save entry for read-only users", async () => {
    renderDetailDirectLink();

    expect(screen.getByRole("heading", { name: "Existing App" })).toBeInTheDocument();
    expect(screen.getByText("existing-app")).toBeInTheDocument();
    expect(screen.getAllByText("Example Organization")).toHaveLength(2);
    expect(await screen.findByText("Basic configuration")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "backToList" })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "application.saveConfig" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "delete" })).not.toBeInTheDocument();
  });

  it("keeps the save entry and readable detail for users with app:write", async () => {
    permissionState.actions.add("app:write");

    renderDetailDirectLink();

    expect(screen.getByRole("heading", { name: "Existing App" })).toBeInTheDocument();
    expect(screen.getByText("existing-app")).toBeInTheDocument();
    expect(await screen.findByText("Basic configuration")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "application.saveConfig" })).toBeEnabled();
    expect(screen.queryByRole("button", { name: "delete" })).not.toBeInTheDocument();
  });
});
