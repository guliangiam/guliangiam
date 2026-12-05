import { render, screen } from "@testing-library/react";
import { createTestWrapper } from "@/test-utils/render";
import SystemInfoPage from "./SystemInfoPage";

const mockGetSystemVersion = vi.fn<(...args: unknown[]) => unknown>();
const mockGetSystemInfo = vi.fn<(...args: unknown[]) => unknown>();
const mockGetSystemHealth = vi.fn<(...args: unknown[]) => unknown>();
const mockHasAction = vi.fn<(...args: unknown[]) => unknown>();

vi.mock("@/shared/api/iam/system", () => ({
  getSystemVersion: () => mockGetSystemVersion(),
  getSystemInfo: () => mockGetSystemInfo(),
  getSystemHealth: () => mockGetSystemHealth(),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    isLoading: false,
    hasAction: mockHasAction,
    hasResource: vi.fn<(...args: unknown[]) => boolean>(),
  }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: string) => fallback ?? key,
    i18n: { language: "en" },
  }),
}));

describe("SystemInfoPage authorization", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockHasAction.mockImplementation((action: unknown) => action === "system:read");
    mockGetSystemVersion.mockResolvedValue({
      version: "v1.0.0",
      buildTime: "2026-12-05",
      commitHash: "abcdef",
      goVersion: "go1.25",
    });
    mockGetSystemInfo.mockResolvedValue({
      goVersion: "go1.25",
      numCPU: 8,
      numGoroutine: 42,
      heapAlloc: 1024,
      heapSys: 2048,
      stackInuse: 512,
      os: "darwin",
      arch: "arm64",
    });
    mockGetSystemHealth.mockResolvedValue({ status: "ok" });
  });

  it("shows a 403 result without mounting any system query when system:read is absent", () => {
    mockHasAction.mockReturnValue(false);

    render(<SystemInfoPage />, { wrapper: createTestWrapper() });

    expect(screen.getByRole("alert")).toBeInTheDocument();
    expect(screen.getByText("403")).toBeInTheDocument();
    expect(screen.getByText("common:forbidden")).toBeInTheDocument();
    expect(screen.queryByText("systemInfo.version")).not.toBeInTheDocument();
    expect(mockGetSystemVersion).not.toHaveBeenCalled();
    expect(mockGetSystemInfo).not.toHaveBeenCalled();
    expect(mockGetSystemHealth).not.toHaveBeenCalled();
  });

  it("renders runtime facts after system:read is granted", async () => {
    render(<SystemInfoPage />, { wrapper: createTestWrapper() });

    expect(await screen.findByText("v1.0.0")).toBeInTheDocument();
    expect(screen.getByText("systemInfo.health")).toBeInTheDocument();
    expect(mockGetSystemVersion).toHaveBeenCalledTimes(1);
    expect(mockGetSystemInfo).toHaveBeenCalledTimes(1);
    expect(mockGetSystemHealth).toHaveBeenCalledTimes(1);
  });
});
