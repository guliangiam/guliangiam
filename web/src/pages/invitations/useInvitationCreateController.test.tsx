import { act, renderHook, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { describe, expect, it, vi, beforeEach } from "vitest";
import { createTestQueryClient, createTestWrapper } from "@/test-utils/render";
import {
  resolveDefaultInvitedBy,
  useInvitationCreateController,
  type InvitationFormValues,
} from "./useInvitationCreateController";

const { mockCreateInvitation, mockMessage, mockNavigate } = vi.hoisted(() => ({
  mockCreateInvitation: vi.fn<(payload: { email: string }) => Promise<unknown>>(),
  mockMessage: {
    success: vi.fn<(content: unknown) => void>(),
    warning: vi.fn<(content: unknown) => void>(),
    error: vi.fn<(content: unknown) => void>(),
  },
  mockNavigate: vi.fn<(to: string) => void>(),
}));

vi.mock("@/shared/api/iam/invitation", () => ({
  createInvitation: (payload: { email: string }) => mockCreateInvitation(payload),
}));
vi.mock("@/shared/api/iam/group", () => ({
  getGroupOptions: vi.fn<(organizationId: string) => Promise<unknown[]>>().mockResolvedValue([]),
}));
vi.mock("@/shared/api/iam/role", () => ({
  getRoleOptions: vi.fn<(organizationId: string) => Promise<unknown[]>>().mockResolvedValue([]),
}));
vi.mock("@/features/session/session-store", () => ({
  useSessionStore: (selector: (state: unknown) => unknown) =>
    selector({ account: { id: "user-1" }, organization: { id: "org-1" } }),
}));
vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});
vi.mock("antd", async (importOriginal) => {
  const actual = await importOriginal<typeof import("antd")>();
  const AppWithMock = Object.assign(actual.App, {
    useApp: () => ({ message: mockMessage, notification: {}, modal: {} }),
  });
  return { ...actual, App: AppWithMock };
});
vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, unknown>) =>
      options ? `${key}:${JSON.stringify(options)}` : key,
  }),
}));

function LocationProbe() {
  const location = useLocation();
  return <span data-testid="location">{location.pathname}</span>;
}

function renderController() {
  const queryClient = createTestQueryClient();
  const Wrapper = createTestWrapper({ queryClient });
  return renderHook(() => useInvitationCreateController(), {
    wrapper: ({ children }) => (
      <MemoryRouter initialEntries={["/invitations/new"]}>
        <Wrapper>
          <Routes>
            <Route path="/invitations/new" element={children} />
            <Route path="/invitations" element={<LocationProbe />} />
          </Routes>
        </Wrapper>
      </MemoryRouter>
    ),
  });
}

const values: InvitationFormValues = {
  organizationId: "org-1",
  emails: "ok@example.com\nbad@example.com",
  roleIds: [],
  groupIds: [],
  invitedBy: "user-1",
  validDays: 7,
};

describe("resolveDefaultInvitedBy", () => {
  it("defaults to the current user only inside the session organization", () => {
    expect(resolveDefaultInvitedBy("user-1", "org-1", "org-1")).toBe("user-1");
    expect(resolveDefaultInvitedBy("user-1", undefined, "org-1")).toBe("user-1");
  });

  it("clears the inviter for a cross-organization target", () => {
    expect(resolveDefaultInvitedBy("user-1", "org-2", "org-1")).toBe("");
  });
});

describe("useInvitationCreateController batch result", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("keeps only failed emails and does not navigate after partial success", async () => {
    mockCreateInvitation.mockImplementation(async ({ email }) => {
      if (email === "bad@example.com") {
        throw Object.assign(new Error("duplicate"), { status: 409, code: "already_exists" });
      }
      return { id: email };
    });
    const { result } = renderController();
    await waitFor(() => expect(result.current.form).toBeTruthy());

    let summary: { succeeded: number; failures: unknown[] } | undefined;
    await act(async () => {
      summary = await result.current.mutation.mutateAsync(values);
    });

    expect(summary?.succeeded).toBe(1);
    expect(summary?.failures).toHaveLength(1);
    expect(result.current.form.getFieldValue("emails")).toBe("bad@example.com");
    expect(mockNavigate).not.toHaveBeenCalled();
    expect(mockMessage.warning).toHaveBeenCalledOnce();
    expect(JSON.stringify(mockMessage.warning.mock.calls)).toContain("bad@example.com");
    expect(JSON.stringify(mockMessage.warning.mock.calls)).toContain("alreadyExists");
  });

  it("keeps all emails when every invite fails", async () => {
    mockCreateInvitation.mockRejectedValue(
      Object.assign(new Error("unavailable"), { status: 503 }),
    );
    const { result } = renderController();

    await act(async () => {
      await result.current.mutation.mutateAsync({ ...values, emails: "bad@example.com" });
    });

    expect(result.current.form.getFieldValue("emails")).toBe("bad@example.com");
    expect(mockNavigate).not.toHaveBeenCalled();
    expect(mockMessage.error).toHaveBeenCalledOnce();
  });

  it("navigates only when every invite succeeds", async () => {
    mockCreateInvitation.mockResolvedValue({ id: "invitation" });
    const { result } = renderController();

    await act(async () => {
      await result.current.mutation.mutateAsync(values);
    });

    expect(mockNavigate).toHaveBeenCalledWith("/invitations");
    expect(mockMessage.success).toHaveBeenCalledOnce();
  });
});
