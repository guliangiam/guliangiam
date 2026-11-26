import { afterEach, describe, expect, it, vi } from "vitest";
import { copyText, readClipboardText } from "./clipboard";

function setClipboard(value: unknown) {
  Object.defineProperty(navigator, "clipboard", { configurable: true, value });
}

afterEach(() => {
  setClipboard(undefined);
});

describe("copyText", () => {
  it("resolves true after the clipboard accepts the text", async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>().mockResolvedValue(undefined);
    setClipboard({ writeText });
    await expect(copyText("secret-value")).resolves.toBe(true);
    expect(writeText).toHaveBeenCalledWith("secret-value");
  });

  it("resolves false instead of throwing when the async clipboard is absent", async () => {
    // 非安全上下文（http 内网 IP）下 navigator.clipboard 为 undefined，
    // 直接取属性会同步抛 TypeError，调用方必须拿到可判定的失败值。
    setClipboard(undefined);
    await expect(copyText("secret-value")).resolves.toBe(false);
  });

  it("resolves false when the clipboard promise rejects", async () => {
    const writeText = vi
      .fn<(text: string) => Promise<void>>()
      .mockRejectedValue(new Error("NotAllowedError"));
    setClipboard({ writeText });
    await expect(copyText("secret-value")).resolves.toBe(false);
  });

  it("resolves false when the clipboard has no writeText", async () => {
    setClipboard({ readText: vi.fn<() => Promise<string>>() });
    await expect(copyText("secret-value")).resolves.toBe(false);
  });
});

describe("readClipboardText", () => {
  it("resolves the clipboard content when available", async () => {
    const readText = vi.fn<() => Promise<string>>().mockResolvedValue('{"a":1}');
    setClipboard({ readText });
    await expect(readClipboardText()).resolves.toBe('{"a":1}');
  });

  it("resolves null instead of throwing when the clipboard is absent", async () => {
    setClipboard(undefined);
    await expect(readClipboardText()).resolves.toBeNull();
  });

  it("resolves null when the read promise rejects", async () => {
    const readText = vi.fn<() => Promise<string>>().mockRejectedValue(new Error("NotAllowedError"));
    setClipboard({ readText });
    await expect(readClipboardText()).resolves.toBeNull();
  });
});
