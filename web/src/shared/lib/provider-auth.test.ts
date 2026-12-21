import { beforeEach, describe, expect, it } from "vitest";
import type { ApplicationItem } from "@/shared/types/domain";
import {
  canStartDirectOAuthProvider,
  getDirectOAuthProviderAuthUrl,
  getDirectWeb3ProviderCallbackUrl,
  getQueryParamsFromState,
  type DirectAuthProvider,
} from "./provider-auth";

/**
 * provider-auth 是「点第三方登录按钮后浏览器去哪」的唯一实现。这里的用例把
 * 每个 provider 类型的跳转形状固定下来：缺 client_id、少了 state、把 redirect_uri
 * 当普通字符串拼（没 encode）都会让用户在第三方页面直接白屏。
 */

const application = {
  name: "console",
  organization: "built-in",
} as unknown as ApplicationItem;

/** 全字段填充，覆盖每个分支所需的最小输入。 */
function provider(type: string, overrides: Partial<DirectAuthProvider> = {}): DirectAuthProvider {
  return {
    name: `${type}-provider`,
    type,
    clientId: "cid",
    clientId2: "cid2",
    domain: "https://tenant.example.com",
    subType: "Internal",
    method: "Normal",
    disableSsl: false,
    signName: "media",
    scopes: "",
    customAuthUrl: "https://custom.example.com/auth",
    appId: "app-1",
    enablePkce: false,
    ...overrides,
  };
}

/** authInfo 里声明过、且前端能直接发起跳转的全部类型。 */
const SUPPORTED_TYPES = [
  "Google",
  "GitHub",
  "QQ",
  "WeChat",
  "Facebook",
  "DingTalk",
  "Weibo",
  "Gitee",
  "LinkedIn",
  "WeCom",
  "Lark",
  "GitLab",
  "ADFS",
  "Baidu",
  "Alipay",
  "GuliangIAM",
  "Infoflow",
  "Apple",
  "AzureAD",
  "AzureADB2C",
  "Slack",
  "Steam",
  "Okta",
  "Douyin",
  "Kwai",
  "Custom",
  "Bilibili",
  "Line",
  "Amazon",
  "Auth0",
  "BattleNet",
  "Bitbucket",
  "Box",
  "CloudFoundry",
  "Dailymotion",
  "Deezer",
  "DigitalOcean",
  "Discord",
  "Dropbox",
  "EveOnline",
  "Fitbit",
  "Gitea",
  "Heroku",
  "InfluxCloud",
  "Instagram",
  "Intercom",
  "Kakao",
  "Lastfm",
  "Mailru",
  "Meetup",
  "MicrosoftOnline",
  "Naver",
  "Nextcloud",
  "OneDrive",
  "Oura",
  "Patreon",
  "PayPal",
  "SalesForce",
  "Shopify",
  "Spotify",
  "Strava",
  "Stripe",
  "Tumblr",
  "Twitch",
  "Twitter",
  "Typetalk",
  "Uber",
  "VK",
  "Wepay",
  "Xero",
  "Yahoo",
  "Yammer",
  "Yandex",
  "Zoom",
  "Telegram",
];

beforeEach(() => {
  window.sessionStorage.clear();
  window.history.replaceState({}, "", "/login?redirect=%2Fdashboard");
});

describe("canStartDirectOAuthProvider", () => {
  it("requires a provider name and type", () => {
    expect(canStartDirectOAuthProvider({})).toBe(false);
    expect(canStartDirectOAuthProvider({ name: "p" })).toBe(false);
    expect(canStartDirectOAuthProvider({ type: "Google" })).toBe(false);
    expect(canStartDirectOAuthProvider(provider("Google"))).toBe(true);
  });

  it("never starts the mini-program type: it has no browser redirect", () => {
    expect(canStartDirectOAuthProvider(provider("WeChatMiniProgram"))).toBe(false);
  });

  it("starts Telegram with or without a client id because it uses the widget", () => {
    expect(canStartDirectOAuthProvider(provider("Telegram", { clientId: "" }))).toBe(true);
  });

  it("requires clientId2 inside the WeChat in-app browser", () => {
    const userAgent = vi.spyOn(navigator, "userAgent", "get");
    userAgent.mockReturnValue("MicroMessenger/8.0");
    expect(canStartDirectOAuthProvider(provider("WeChat", { clientId2: "" }))).toBe(false);
    expect(canStartDirectOAuthProvider(provider("WeChat"))).toBe(true);
    userAgent.mockRestore();
  });

  it("refuses the WeChat media-account variant that cannot round-trip", () => {
    expect(
      canStartDirectOAuthProvider(
        provider("WeChat", { clientId: "", disableSsl: true, signName: "media" }),
      ),
    ).toBe(false);
  });

  it("requires appId for the internal WeCom app and nothing extra for third-party", () => {
    expect(canStartDirectOAuthProvider(provider("WeCom", { appId: "" }))).toBe(false);
    expect(canStartDirectOAuthProvider(provider("WeCom"))).toBe(true);
    expect(
      canStartDirectOAuthProvider(provider("WeCom", { subType: "Third-party", clientId: "" })),
    ).toBe(false);
  });

  it("requires clientId, domain and appId for AzureADB2C", () => {
    expect(canStartDirectOAuthProvider(provider("AzureADB2C", { domain: "" }))).toBe(false);
    expect(canStartDirectOAuthProvider(provider("AzureADB2C"))).toBe(true);
  });

  it("requires the custom auth url for custom providers", () => {
    expect(canStartDirectOAuthProvider(provider("Custom", { customAuthUrl: "" }))).toBe(false);
    expect(canStartDirectOAuthProvider(provider("CustomSso"))).toBe(true);
  });

  it("rejects unknown provider types even with a client id", () => {
    expect(canStartDirectOAuthProvider(provider("NotAProvider"))).toBe(false);
  });
});

describe("getDirectOAuthProviderAuthUrl", () => {
  it("returns null when the application, name or type is missing", async () => {
    await expect(getDirectOAuthProviderAuthUrl(null, provider("Google"))).resolves.toBeNull();
    await expect(
      getDirectOAuthProviderAuthUrl(application, { type: "Google" }),
    ).resolves.toBeNull();
  });

  it("returns null for an unknown provider type", async () => {
    await expect(
      getDirectOAuthProviderAuthUrl(application, provider("NotAProvider")),
    ).resolves.toBeNull();
  });

  it.each(SUPPORTED_TYPES)("builds a browser-safe auth url for %s", async (type) => {
    const url = await getDirectOAuthProviderAuthUrl(application, provider(type));

    expect(typeof url).toBe("string");
    expect(url).not.toBe("");
    // 每个地址都必须是绝对地址，相对地址会被 OAuth 服务端拒绝。
    expect(url?.startsWith("http")).toBe(true);
    expect(url).not.toContain("undefined");
  });

  it("has no auth url for the mini-program type", async () => {
    await expect(
      getDirectOAuthProviderAuthUrl(application, provider("WeChatMiniProgram")),
    ).resolves.toBeNull();
  });

  it("stashes the PKCE verifier in sessionStorage before leaving the page", async () => {
    await getDirectOAuthProviderAuthUrl(application, provider("Google"));

    const verifierKeys = Object.keys(window.sessionStorage).filter((key) =>
      key.startsWith("pkce_verifier_"),
    );
    expect(verifierKeys).toHaveLength(1);
    expect(window.sessionStorage.getItem(verifierKeys[0])?.length).toBeGreaterThan(20);
  });

  it("adds the PKCE challenge only when the provider enables it", async () => {
    const withoutPkce = await getDirectOAuthProviderAuthUrl(
      application,
      provider("Custom", { enablePkce: false }),
    );
    expect(withoutPkce).not.toContain("code_challenge=");

    const withPkce = await getDirectOAuthProviderAuthUrl(
      application,
      provider("Custom", { enablePkce: true }),
    );
    expect(withPkce).toContain("code_challenge=");
    expect(withPkce).toContain("code_challenge_method=S256");
  });

  it("honours the deployment's forced redirect origin", async () => {
    const forced = {
      name: "console",
      organization: "built-in",
      forcedRedirectOrigin: "https://iam.example.com",
    } as unknown as ApplicationItem;

    const url = await getDirectOAuthProviderAuthUrl(forced, provider("Google"));
    expect(url).toContain("redirect_uri=https://iam.example.com/callback");
  });

  it("uses the mini-program endpoint inside the WeChat browser", async () => {
    const userAgent = vi.spyOn(navigator, "userAgent", "get");
    userAgent.mockReturnValue("MicroMessenger/8.0");

    const url = await getDirectOAuthProviderAuthUrl(application, provider("WeChat"));
    expect(url).toContain("appid=cid2");
    expect(url).toContain("snsapi_userinfo");
    userAgent.mockRestore();
  });

  it("bounces back to the local callback for the WeChat media-account variant", async () => {
    const mediaProvider = provider("WeChat", {
      clientId: "",
      disableSsl: true,
      signName: "media",
    });

    expect(await getDirectOAuthProviderAuthUrl(application, mediaProvider)).toBeNull();
    const withCode = await getDirectOAuthProviderAuthUrl(
      application,
      mediaProvider,
      "signup",
      "abc",
    );
    expect(withCode).toContain("code=wechat_oa:abc");
    expect(withCode).toContain("/callback?state=");
  });

  it("refuses the internal WeCom silent mode that has no silent endpoint", async () => {
    await expect(
      getDirectOAuthProviderAuthUrl(application, provider("WeCom", { method: "Unknown" })),
    ).resolves.toBeNull();
  });

  it("keeps the WeCom third-party normal mode on the service-app endpoint", async () => {
    const url = await getDirectOAuthProviderAuthUrl(
      application,
      provider("WeCom", { subType: "Third-party", method: "Normal" }),
    );
    expect(url).toContain("login_type=ServiceApp");
  });

  it("treats `Custom*` types as one custom provider family", async () => {
    const url = await getDirectOAuthProviderAuthUrl(application, provider("CustomSso"));
    expect(url).toContain("https://custom.example.com/auth");
    expect(url).toContain("client_id=cid");
  });

  it("returns null when a custom provider has no auth url", async () => {
    await expect(
      getDirectOAuthProviderAuthUrl(application, provider("Custom", { customAuthUrl: "" })),
    ).resolves.toBeNull();
  });

  it("routes Telegram through the local login page, not the raw widget", async () => {
    const url = await getDirectOAuthProviderAuthUrl(application, provider("Telegram"));
    expect(url).toContain("/telegram-login?state=");
  });

  it("expands a shared application name with its organization", async () => {
    const shared = {
      name: "console",
      organization: "org-42",
      isShared: true,
    } as unknown as ApplicationItem;

    expect(getDirectWeb3ProviderCallbackUrl(shared, provider("MetaMask"))).toContain(
      `/callback?state=${window.btoa(
        "?redirect=%2Fdashboard&application=console-org-org-42&provider=MetaMask-provider&method=signup",
      )}`,
    );
  });
});

describe("getDirectWeb3ProviderCallbackUrl", () => {
  it("returns null without an application or a provider identity", () => {
    expect(getDirectWeb3ProviderCallbackUrl(null, provider("MetaMask"))).toBeNull();
    expect(getDirectWeb3ProviderCallbackUrl(application, { type: "MetaMask" })).toBeNull();
  });

  it("encodes the method and, for linking, the originating path", () => {
    const url = getDirectWeb3ProviderCallbackUrl(application, provider("MetaMask"), "link");

    const state = decodeURIComponent(String(url).split("state=")[1]);
    const query = getQueryParamsFromState(state);
    expect(query).toContain("method=link");
    expect(query).toContain("from=%2Flogin%3Fredirect%3D%252Fdashboard");
    expect(query).toContain("provider=MetaMask-provider");
  });
});

describe("getQueryParamsFromState", () => {
  it("prefers the short state kept in sessionStorage", () => {
    window.sessionStorage.setItem("Google-provider", "?application=console&provider=Google");

    expect(getQueryParamsFromState("Google-provider")).toBe("?application=console&provider=Google");
  });

  it("falls back to decoding the base64 state", () => {
    expect(getQueryParamsFromState(window.btoa("?application=console"))).toBe(
      "?application=console",
    );
  });
});
