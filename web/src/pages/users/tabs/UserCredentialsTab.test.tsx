import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import UserCredentialsTab from "./UserCredentialsTab";
import { formatDateTime } from "./types";
import type { UserDetail } from "./types";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    hasAction: () => false,
    hasMenu: () => true,
    hasResource: () => true,
    permissions: { menus: [], actions: [], resources: [] },
  }),
}));

// 键名与后端 credentialSummary 投影一致（internal/app/users/mapper.go）。
function userWithSummary(credentialSummary: Record<string, unknown>): UserDetail {
  return {
    id: "u1",
    username: "alice",
    lastSigninAt: "2026-04-01T00:00:00Z",
    recoveryCodes: ["r1", "r2"],
    credentialSummary,
  } as unknown as UserDetail;
}

describe("UserCredentialsTab 账户概览", () => {
  it("renders the algorithm and timestamps carried by the API", () => {
    const user = userWithSummary({
      hasPassword: true,
      passwordAlgo: "argon2id",
      passwordUpdatedAt: "2026-02-01T00:00:00Z",
      hasAccessKey: true,
      accessKeyMasked: "AKIA****3F",
      accessSecretRotatedAt: "2026-03-01T00:00:00Z",
      needUpdatePassword: false,
    });
    render(<UserCredentialsTab user={user} />, { wrapper: createTestWrapper() });

    expect(screen.getByText("argon2id")).toBeInTheDocument();
    expect(screen.getByText("AKIA****3F")).toBeInTheDocument();
    expect(screen.getByText(formatDateTime("2026-02-01T00:00:00Z"))).toBeInTheDocument();
    expect(screen.getByText(formatDateTime("2026-03-01T00:00:00Z"))).toBeInTheDocument();
  });

  it("shows a dash instead of an empty cell when a value is absent", () => {
    render(<UserCredentialsTab user={userWithSummary({ hasPassword: false })} />, {
      wrapper: createTestWrapper(),
    });

    expect(screen.getAllByText("-").length).toBeGreaterThan(0);
  });
});
