import { describe, expect, it } from "vitest";
import i18n, {
  ensureInitialLanguage,
  ensureResourceNamespace,
  loadLanguageResources,
  normalizeLanguage,
} from "./index";

/**
 * 语言包是按语言拆分的独立 chunk：少一个 loader 或键名写错，只有该语言的
 * 用户会看到一整屏 key（例如 `common:save`）。这里把每个随包发布的语言都
 * 真正加载一次，并校验 common/auth/resource/help 四个命名空间都到位。
 */

const CORE_LANGUAGES = [
  "en",
  "zh-TW",
  "ja",
  "ko",
  "de",
  "fr",
  "es",
  "pt",
  "vi",
  "pl",
  "tr",
  "uk",
  "ru",
];
const SHELL_LANGUAGES = ["zh-CN", ...CORE_LANGUAGES];
const NAMESPACES = ["common", "auth", "resource", "help"];

describe("normalizeLanguage", () => {
  it.each([
    ["", "zh-CN"],
    ["zh", "zh-CN"],
    ["zh-CN", "zh-CN"],
    ["zh-Hans", "zh-CN"],
    ["zh-Hant", "zh-TW"],
    ["zh-TW", "zh-TW"],
    ["zh-HK", "zh-TW"],
    ["en-US", "en"],
    ["de-AT", "de"],
    ["ja", "ja"],
  ])("maps %s to %s", (input, expected) => {
    expect(normalizeLanguage(input)).toBe(expected);
  });
});

describe("loadLanguageResources", () => {
  it.each(SHELL_LANGUAGES)("loads every namespace for %s", async (lng) => {
    await loadLanguageResources(lng);

    for (const ns of NAMESPACES) {
      expect(i18n.hasResourceBundle(lng, ns)).toBe(true);
    }
  });

  it("loads the common and auth bundles for every non-default language", async () => {
    for (const lng of CORE_LANGUAGES) {
      await loadLanguageResources(lng);
      expect(i18n.hasResourceBundle(lng, "common")).toBe(true);
      expect(i18n.hasResourceBundle(lng, "auth")).toBe(true);
    }
  });

  it("is idempotent: loading twice does not throw or duplicate work", async () => {
    await loadLanguageResources("en");
    await expect(loadLanguageResources("en")).resolves.toBeUndefined();
    expect(i18n.hasResourceBundle("en", "resource")).toBe(true);
  });

  it("translates a real key from a lazily loaded language", async () => {
    await loadLanguageResources("en");

    const translated = i18n.t("save", { ns: "common", lng: "en" });
    expect(translated).not.toBe("save");
    expect(translated.length).toBeGreaterThan(0);
  });
});

describe("ensureResourceNamespace", () => {
  it("normalizes a region tag before loading the resource namespace", async () => {
    await ensureResourceNamespace("de-AT");

    expect(i18n.hasResourceBundle("de", "resource")).toBe(true);
  });
});

describe("ensureInitialLanguage", () => {
  it("loads the detected language without switching away from a bundled one", async () => {
    await i18n.changeLanguage("zh-CN");
    const original = navigator.language;
    Object.defineProperty(navigator, "language", { configurable: true, value: "zh-CN" });

    await ensureInitialLanguage();

    expect(i18n.language).toBe("zh-CN");
    Object.defineProperty(navigator, "language", { configurable: true, value: original });
  });

  it("loads the detected language bundle when it differs from the bundled fallback", async () => {
    await i18n.changeLanguage("zh-CN");
    const original = navigator.language;
    Object.defineProperty(navigator, "language", { configurable: true, value: "en-US" });

    await ensureInitialLanguage();

    // 检测到的语言必须先落盘资源，否则首帧会短暂显示 zh-CN 回退文案。
    expect(i18n.hasResourceBundle("en", "common")).toBe(true);
    expect(i18n.hasResourceBundle("en", "auth")).toBe(true);
    Object.defineProperty(navigator, "language", { configurable: true, value: original });
  });
});
