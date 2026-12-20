import { describe, expect, it } from "vitest";
import type { ApplicationItem, UserDetailItem } from "@/shared/types/domain";
import {
  buildPromptRedirectPath,
  buildPromptUpdate,
  getAffiliationPromptConfig,
  getPromptedProviderItems,
  getPromptedSignupItems,
  hasPromptPage,
  isAffiliationPrompted,
  isPromptAnswered,
  isProviderPrompted,
  isSignupItemPrompted,
  toPromptDraftUserFrom,
} from "./auth-prompt";

/**
 * Prompt 页是登录后「补齐缺失资料」的关卡。这里的判定决定用户会不会被卡住，
 * 以及回写哪些列：判错「已回答」会让必填项被跳过，判错「未回答」会让用户
 * 陷入无法通过的循环。断言集中在判定结果与回写 payload。
 */

function application(overrides: Partial<ApplicationItem> = {}) {
  return {
    owner: "admin",
    name: "console",
    displayName: "Console",
    providers: [],
    signupItems: [],
    ...overrides,
  } as unknown as ApplicationItem;
}

function providerItem(type: string, prompted: boolean, category = "OAuth") {
  return {
    name: `${type}-p`,
    provider: { name: `${type}-p`, type, category },
    prompted,
  };
}

function signupItem(name: string, prompted = true, visible = true) {
  return { name, visible, prompted };
}

function user(overrides: Partial<UserDetailItem> = {}) {
  return {
    owner: "admin",
    name: "bob",
    countryCode: "US",
    region: "CA",
    affiliation: "",
    address: [],
    score: 0,
    ...overrides,
  } as unknown as UserDetailItem;
}

describe("provider prompting", () => {
  it("never prompts an item without a provider", () => {
    expect(isProviderPrompted({ name: "x", provider: undefined, prompted: true } as never)).toBe(
      false,
    );
  });

  it.each(["OAuth", "SAML", "Web3"])("prompts a %s provider only when flagged", (category) => {
    expect(isProviderPrompted(providerItem("Google", true, category) as never)).toBe(true);
    expect(isProviderPrompted(providerItem("Google", false, category) as never)).toBe(false);
  });

  it("ignores provider categories that cannot be linked from the prompt page", () => {
    expect(isProviderPrompted(providerItem("LDAP", true, "LDAP") as never)).toBe(false);
  });

  it("never prompts the mini-program provider because it cannot round-trip", () => {
    expect(isProviderPrompted(providerItem("WeChatMiniProgram", true) as never)).toBe(false);
  });

  it("skips string entries in the providers array", () => {
    const app = application({
      providers: ["legacy-provider", providerItem("GitHub", true)],
    } as never);

    expect(getPromptedProviderItems(app)).toHaveLength(1);
  });

  it("returns an empty list without an application", () => {
    expect(getPromptedProviderItems(null)).toEqual([]);
    expect(getPromptedSignupItems(null)).toEqual([]);
  });
});

describe("signup item prompting", () => {
  it("requires both visible and prompted", () => {
    expect(isSignupItemPrompted(signupItem("Email") as never)).toBe(true);
    expect(isSignupItemPrompted(signupItem("Email", true, false) as never)).toBe(false);
    expect(isSignupItemPrompted(signupItem("Email", false, true) as never)).toBe(false);
  });

  it("detects the affiliation item by its reserved name", () => {
    const withAffiliation = application({
      signupItems: [signupItem("Affiliation"), signupItem("Email")],
    } as never);
    const withoutAffiliation = application({ signupItems: [signupItem("Email")] } as never);

    expect(isAffiliationPrompted(withAffiliation)).toBe(true);
    expect(isAffiliationPrompted(withoutAffiliation)).toBe(false);
  });
});

describe("getAffiliationPromptConfig", () => {
  it("returns an empty config without an affiliation url", () => {
    expect(getAffiliationPromptConfig(application())).toEqual({
      addressUrl: "",
      optionUrl: "",
      hasStructuredOptions: false,
    });
    expect(getAffiliationPromptConfig(null).addressUrl).toBe("");
  });

  it("splits the stored `address|option` url pair", () => {
    const config = getAffiliationPromptConfig(
      application({ affiliationUrl: "https://a.example.com|https://b.example.com" } as never),
    );

    expect(config).toEqual({
      addressUrl: "https://a.example.com",
      optionUrl: "https://b.example.com",
      hasStructuredOptions: true,
    });
  });

  it("keeps free-form input when only the address endpoint is configured", () => {
    const config = getAffiliationPromptConfig(
      application({ affiliationUrl: "https://a.example.com" } as never),
    );

    expect(config.hasStructuredOptions).toBe(false);
    expect(config.optionUrl).toBe("");
  });
});

describe("hasPromptPage", () => {
  it("is false without an application", () => {
    expect(hasPromptPage(null)).toBe(false);
  });

  it("is false when nothing needs to be filled in", () => {
    expect(hasPromptPage(application({ signupItems: [signupItem("Email")] } as never))).toBe(false);
  });

  it.each([
    ["a prompted provider", application({ providers: [providerItem("GitHub", true)] } as never)],
    [
      "a prompted country/region",
      application({ signupItems: [signupItem("Country/Region")] } as never),
    ],
    ["a prompted affiliation", application({ signupItems: [signupItem("Affiliation")] } as never)],
  ])("is true with %s", (_label, app) => {
    expect(hasPromptPage(app)).toBe(true);
  });
});

describe("isPromptAnswered", () => {
  it("treats a missing application as answered so the user is not trapped", () => {
    expect(isPromptAnswered(null, null)).toBe(true);
  });

  it("blocks until the prompted affiliation is filled in", () => {
    const app = application({ signupItems: [signupItem("Affiliation")] } as never);

    expect(isPromptAnswered(null, app)).toBe(false);
    expect(isPromptAnswered(user({ affiliation: "" }), app)).toBe(false);
    expect(isPromptAnswered(user({ affiliation: "Acme" }), app)).toBe(true);
  });

  it("blocks until each prompted provider is linked on the user record", () => {
    const app = application({ providers: [providerItem("GitHub", true)] } as never);

    expect(isPromptAnswered(user(), app)).toBe(false);
    expect(isPromptAnswered(user({ github: "" } as never), app)).toBe(false);
    expect(isPromptAnswered(user({ github: "octocat" } as never), app)).toBe(true);
  });

  it("rejects a provider config without a resolvable type", () => {
    const app = application({
      providers: [{ name: "broken", provider: { category: "OAuth" }, prompted: true }],
    } as never);

    expect(isPromptAnswered(user(), app)).toBe(false);
  });

  it("requires a region only for the country/region item", () => {
    const app = application({ signupItems: [signupItem("Country/Region")] } as never);

    expect(isPromptAnswered(null, app)).toBe(false);
    expect(isPromptAnswered(user({ region: "" }), app)).toBe(false);
    expect(isPromptAnswered(user({ region: "CA" }), app)).toBe(true);
  });

  it("ignores signup items that are not the region item", () => {
    const app = application({ signupItems: [signupItem("Display name")] } as never);

    expect(isPromptAnswered(user({ region: "" }), app)).toBe(true);
  });
});

describe("toPromptDraftUserFrom", () => {
  it("returns null without a prompt user", () => {
    expect(toPromptDraftUserFrom("admin", null)).toBeNull();
  });

  it("flattens the linked providers and non-string profile fields", () => {
    const draft = toPromptDraftUserFrom("admin", {
      username: "bob",
      profile: { countryCode: 42, region: "CA" },
      linkedProviders: { github: "octocat" },
    } as never);

    expect(draft).toMatchObject({
      owner: "admin",
      name: "bob",
      countryCode: "",
      region: "CA",
      github: "octocat",
    });
  });
});

describe("buildPromptUpdate", () => {
  it("returns null without an application or a user", () => {
    expect(buildPromptUpdate({ application: null, user: user(), includeRegion: true })).toBeNull();
    expect(
      buildPromptUpdate({ application: application(), user: null, includeRegion: true }),
    ).toBeNull();
  });

  it("returns null when nothing is being prompted", () => {
    expect(
      buildPromptUpdate({ application: application(), user: user(), includeRegion: false }),
    ).toBeNull();
  });

  it("writes the affiliation columns together with the score", () => {
    const update = buildPromptUpdate({
      application: application({ signupItems: [signupItem("Affiliation")] } as never),
      user: user({ affiliation: "Acme", score: 7 }),
      includeRegion: false,
    });

    expect(update?.columns).toEqual(["address", "affiliation", "score"]);
    expect(update?.payload).toEqual({ address: [], affiliation: "Acme", score: 7 });
  });

  it("adds the region column when only the region is prompted", () => {
    const update = buildPromptUpdate({
      application: application({ signupItems: [signupItem("Country/Region")] } as never),
      user: user({ region: "NY" }),
      includeRegion: true,
    });

    expect(update?.columns).toEqual(["region"]);
    expect(update?.payload).toEqual({ region: "NY" });
  });

  it("falls back to the request owner when the user has none", () => {
    const update = buildPromptUpdate({
      application: application({ signupItems: [signupItem("Affiliation")] } as never),
      user: user({ owner: "", affiliation: "Acme" }),
      fallbackOwner: "built-in",
      includeRegion: false,
    });

    expect(update?.owner).toBe("built-in");
    expect(update?.name).toBe("bob");
  });
});

describe("buildPromptRedirectPath", () => {
  it("encodes the application name and keeps the oauth query intact", () => {
    const path = buildPromptRedirectPath({
      applicationName: "console app",
      redirectUri: "https://client.example.com/cb",
      code: "c-1",
      state: "s t",
    });

    expect(path.startsWith("/prompt/console%20app?")).toBe(true);
    const query = new URLSearchParams(path.split("?")[1]);
    expect(query.get("redirectUri")).toBe("https://client.example.com/cb");
    expect(query.get("code")).toBe("c-1");
    expect(query.get("state")).toBe("s t");
  });
});
