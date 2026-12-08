import { afterEach, describe, expect, it, vi } from "vitest";
import { message } from "antd";
import { copyWithFeedback } from "./copy-feedback";

function setClipboard(value: unknown) {
  Object.defineProperty(navigator, "clipboard", { configurable: true, value });
}

const successSpy = vi.spyOn(message, "success");
const warningSpy = vi.spyOn(message, "warning");

afterEach(() => {
  setClipboard(undefined);
  vi.clearAllMocks();
});

describe("copyWithFeedback", () => {
  it("reports success after the clipboard accepts the text", async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>().mockResolvedValue(undefined);
    setClipboard({ writeText });

    await expect(copyWithFeedback("issuer-value")).resolves.toBe(true);

    expect(writeText).toHaveBeenCalledWith("issuer-value");
    expect(successSpy).toHaveBeenCalledTimes(1);
    expect(warningSpy).not.toHaveBeenCalled();
  });

  it("keeps a caller-supplied success caption", async () => {
    setClipboard({
      writeText: vi.fn<(text: string) => Promise<void>>().mockResolvedValue(undefined),
    });

    await copyWithFeedback('{"a":1}', "theme caption");

    expect(successSpy).toHaveBeenCalledWith("theme caption");
  });

  it("prompts for a manual copy instead of throwing when the clipboard is absent", async () => {
    // 非安全上下文（http 内网 IP）下 navigator.clipboard 为 undefined，
    // 旧代码在取属性时同步抛 TypeError，用户点了复制按钮没有任何反馈。
    setClipboard(undefined);

    await expect(copyWithFeedback("issuer-value")).resolves.toBe(false);

    expect(warningSpy).toHaveBeenCalledTimes(1);
    expect(successSpy).not.toHaveBeenCalled();
  });

  it("prompts for a manual copy when the clipboard promise rejects", async () => {
    setClipboard({
      writeText: vi
        .fn<(text: string) => Promise<void>>()
        .mockRejectedValue(new Error("NotAllowedError")),
    });

    await expect(copyWithFeedback("issuer-value")).resolves.toBe(false);

    expect(warningSpy).toHaveBeenCalledTimes(1);
  });

  it("resolves the hint through i18n instead of leaking the key", async () => {
    // 提示文案必须在预加载的 en 资源里有值，否则界面直接显示键名。
    setClipboard(undefined);
    await copyWithFeedback("issuer-value");

    const [text] = warningSpy.mock.calls[0] as unknown as [string];
    expect(typeof text).toBe("string");
    expect(text).not.toBe("clipboardUnavailable");
  });
});
