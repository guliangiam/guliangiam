import { describe, expect, it } from "vitest";

import type { ApplicationItem } from "@/shared/types/domain";
import {
  deriveSigninState,
  isPasswordFormVisible,
  isSigninDisabled,
  resolveSigninState,
} from "./signin-state";

// DES-015 §4.5 五条必测：空数组允许 / 含口令允许 / 显式 SSO-only / 停用态 /
// 未知值 fail-close。判定必须与后端 domain.DeriveSigninState 同规则。
describe("deriveSigninState", () => {
  it("treats an empty array as unconfigured and allows password login", () => {
    const state = deriveSigninState({ signinMethods: [] });
    expect(state.state).toBe("unconfigured");
    expect(state.passwordAllowed).toBe(true);
    // 未配置等同存量行为：强制改密与口令过期照常适用。
    expect(state.passwordPolicyApplies).toBe(true);
    expect(state.mfaRequired).toBe(false);
  });

  it("treats password + oidc as mixed", () => {
    const state = deriveSigninState({ signinMethods: ["password", "oidc"] });
    expect(state.state).toBe("mixed");
    expect(state.passwordAllowed).toBe(true);
    expect(state.localCredential).toBe(true);
    expect(state.passwordPolicyApplies).toBe(true);
  });

  it("treats an explicit non-password list as sso_only and forces MFA", () => {
    const state = deriveSigninState({ signinMethods: ["oidc"] });
    expect(state.state).toBe("sso_only");
    expect(state.passwordAllowed).toBe(false);
    expect(state.passwordPolicyApplies).toBe(false);
    // 无本地凭据来源，第二因素必须强制。
    expect(state.mfaRequired).toBe(true);
  });

  it("marks the disabled state with its source and takes the stricter layer", () => {
    const appOnly = deriveSigninState({
      applicationDisableSignin: true,
      signinMethods: ["password"],
    });
    expect(appOnly.state).toBe("disabled");
    expect(appOnly.disabledSource).toBe("application");
    expect(isPasswordFormVisible(appOnly)).toBe(false);
    expect(isSigninDisabled(appOnly)).toBe(true);

    const both = deriveSigninState({
      organizationDisableSignin: true,
      applicationDisableSignin: true,
      signinMethods: ["password"],
    });
    expect(both.state).toBe("disabled");
    expect(both.disabledSource).toBe("organization_and_application");
  });

  it("fails closed on unknown values without guessing a similar key", () => {
    const state = deriveSigninState({ signinMethods: ["Passwrod"] });
    expect(state.state).toBe("sso_only");
    expect(state.passwordAllowed).toBe(false);
    expect(state.unknownMethods).toEqual(["Passwrod"]);
  });
});

describe("deriveSigninState edge cases", () => {
  it("normalizes legacy display values and whitespace", () => {
    const state = deriveSigninState({ signinMethods: ["  Password  "] });
    expect(state.state).toBe("mixed");
    expect(state.passwordAllowed).toBe(true);
    expect(state.unknownMethods).toEqual([]);
  });

  it("treats LDAP as password-based but without a local credential", () => {
    const state = deriveSigninState({ signinMethods: ["LDAP"] });
    expect(state.state).toBe("mixed");
    expect(state.passwordAllowed).toBe(true);
    expect(state.localCredential).toBe(false);
    expect(state.passwordPolicyApplies).toBe(false);
  });

  it("does not treat webauthn as a password method", () => {
    const state = deriveSigninState({ signinMethods: ["WebAuthn"] });
    expect(state.state).toBe("sso_only");
    expect(state.passwordAllowed).toBe(false);
  });
});

describe("resolveSigninState", () => {
  it("prefers the server projection", () => {
    const application = {
      signinMethods: ["password"],
      signinState: {
        state: "sso_only",
        passwordAllowed: false,
        localCredential: false,
        passwordPolicyApplies: false,
        mfaRequired: true,
        disabledSource: "none",
      },
    } as unknown as ApplicationItem;
    expect(resolveSigninState(application).state).toBe("sso_only");
  });

  it("falls back to local derivation for payloads without the projection", () => {
    const application = {
      signinMethods: ["oidc"],
    } as unknown as ApplicationItem;
    expect(resolveSigninState(application).state).toBe("sso_only");
  });

  it("falls back when the projection carries an unknown state", () => {
    const application = {
      signinMethods: ["password"],
      signinState: {
        state: "mystery",
        passwordAllowed: false,
      },
    } as unknown as ApplicationItem;
    const state = resolveSigninState(application);
    expect(state.state).toBe("mixed");
    expect(state.passwordAllowed).toBe(true);
  });

  it("treats a missing application as unconfigured", () => {
    expect(resolveSigninState(null).state).toBe("unconfigured");
  });
});
