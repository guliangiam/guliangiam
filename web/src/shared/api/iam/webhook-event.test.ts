import { beforeEach, describe, expect, it, vi } from "vitest";
import { getIamWebhookEvents, getIamWebhookEventsPaginated } from "./webhook-event";

const mockRequestDocumentJson = vi.fn<(...args: unknown[]) => unknown>();

vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return {
    ...actual,
    requestDocumentJson: (...args: unknown[]) => mockRequestDocumentJson(...args),
  };
});

describe("webhook event list search", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockRequestDocumentJson.mockResolvedValue({
      items: [],
      page: { page: 2, pageSize: 10, total: 0 },
    });
  });

  it.each([
    ["unpaginated", getIamWebhookEvents],
    ["paginated", getIamWebhookEventsPaginated],
  ] as const)(
    "maps search to the backend eventType filter for %s requests",
    async (_, fetchEvents) => {
      await fetchEvents("webhook-1", {
        page: 2,
        pageSize: 10,
        search: "order.paid",
        filters: { status: "delivered" },
      });

      const url = new URL(String(mockRequestDocumentJson.mock.calls[0]?.[0]), "https://iam.test");
      expect(url.pathname).toBe("/api/v1/webhooks/webhook-1/events");
      expect(url.searchParams.get("eventType")).toBe("order.paid");
      expect(url.searchParams.get("status")).toBe("delivered");
      expect(url.searchParams.get("page")).toBe("2");
      expect(url.searchParams.get("pageSize")).toBe("10");
      expect(url.searchParams.has("keyword")).toBe(false);
      expect(url.searchParams.has("search")).toBe(false);
    },
  );

  it("omits the eventType filter when search is empty", async () => {
    await getIamWebhookEventsPaginated("webhook-1", { page: 1, search: "" });

    const url = new URL(String(mockRequestDocumentJson.mock.calls[0]?.[0]), "https://iam.test");
    expect(url.searchParams.has("eventType")).toBe(false);
    expect(url.searchParams.has("keyword")).toBe(false);
  });
});
