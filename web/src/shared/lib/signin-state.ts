import type { ApplicationItem } from "@/shared/types/domain";

import {
  SIGNIN_METHOD_SPECS,
  normalizeSigninMethod,
  type SigninMethodKey,
} from "./signin-methods.generated";

/**
 * 登录方式四态（DES-015 §4.5）。
 *
 * 四态分离的理由是处理路径不同：停用要展示停用提示、未配置等同存量允许口令、
 * 仅 SSO 要隐藏口令表单并强制 MFA、mixed 按常规策略。用同一个布尔表达会让文案
 * 与安全动作互相串线。
 */
export const SIGNIN_STATES = ["disabled", "unconfigured", "sso_only", "mixed"] as const;

export type SigninState = (typeof SIGNIN_STATES)[number];

export type SigninDisabledSource =
  | "none"
  | "organization"
  | "application"
  | "organization_and_application";

export type SigninStateProjection = {
  state: SigninState;
  passwordAllowed: boolean;
  localCredential: boolean;
  passwordPolicyApplies: boolean;
  mfaRequired: boolean;
  disabledSource: SigninDisabledSource;
  unknownMethods?: string[];
};

const EMPTY_PROJECTION: SigninStateProjection = {
  state: "unconfigured",
  passwordAllowed: true,
  localCredential: true,
  passwordPolicyApplies: true,
  mfaRequired: false,
  disabledSource: "none",
};

/** 是否为已知的四态取值：后端投影漂移时不得当成合法状态消费。 */
export function isSigninState(value: unknown): value is SigninState {
  return typeof value === "string" && (SIGNIN_STATES as readonly string[]).includes(value);
}

/**
 * 四态派生（与后端 `domain.DeriveSigninState` 同规则）。
 *
 * 判定顺序（命中即停，不允许同时命中两个状态）：
 *  1. 组织级或应用级 disable_signin 为真 → disabled（取更严格者）。
 *  2. signin_methods 为空数组 → unconfigured（等同存量允许口令）。
 *  3. 已知方法里存在 passwordBased=true → mixed。
 *  4. 其余（显式非空但无口令方法，或全部值未知而 fail-close）→ sso_only。
 *
 * 纯函数：登录页优先消费后端投影，此函数只用于尚未带投影的载荷（如定制页预览）
 * 与投影漂移时的兜底，两处不得各自再写第三份判定。
 */
export function deriveSigninState(values: {
  organizationDisableSignin?: boolean | null;
  applicationDisableSignin?: boolean | null;
  signinMethods?: readonly string[] | null;
}): SigninStateProjection {
  const organizationDisable = values.organizationDisableSignin === true;
  const applicationDisable = values.applicationDisableSignin === true;

  if (organizationDisable || applicationDisable) {
    return {
      state: "disabled",
      passwordAllowed: false,
      localCredential: false,
      passwordPolicyApplies: false,
      mfaRequired: false,
      disabledSource:
        organizationDisable && applicationDisable
          ? "organization_and_application"
          : organizationDisable
            ? "organization"
            : "application",
    };
  }

  const rawMethods = (values.signinMethods ?? []).filter((method) => (method ?? "").trim() !== "");
  if (rawMethods.length === 0) {
    return { ...EMPTY_PROJECTION };
  }

  let passwordBased = false;
  let localCredential = false;
  const unknownMethods: string[] = [];
  for (const raw of rawMethods) {
    const key: SigninMethodKey | null = normalizeSigninMethod(raw);
    if (!key) {
      // 未知值 fail-close：不计入口令能力，不猜测相似键，原样上报供人工核对。
      if (!unknownMethods.includes(raw)) {
        unknownMethods.push(raw);
      }
      continue;
    }
    const spec = SIGNIN_METHOD_SPECS[key];
    if (spec.passwordBased) {
      passwordBased = true;
    }
    if (spec.localCredential) {
      localCredential = true;
    }
  }
  unknownMethods.sort();

  if (passwordBased) {
    return {
      state: "mixed",
      passwordAllowed: true,
      localCredential,
      passwordPolicyApplies: localCredential,
      mfaRequired: false,
      disabledSource: "none",
      unknownMethods,
    };
  }

  return {
    state: "sso_only",
    passwordAllowed: false,
    localCredential: false,
    passwordPolicyApplies: false,
    mfaRequired: true,
    disabledSource: "none",
    unknownMethods,
  };
}

/**
 * 解析应用的四态投影。
 *
 * 后端在 `applications/resolve` 与 `by-client-id` 的公开投影里已给出 `signinState`
 * （单一派生），登录页只消费它；只有在载荷尚未携带投影（旧缓存、定制页预览）
 * 时才回落到同规则的本地派生。
 */
export function resolveSigninState(
  application: Pick<ApplicationItem, "signinMethods" | "signinState" | "disableSignin"> | null,
): SigninStateProjection {
  const projected = application?.signinState;
  if (projected && isSigninState(projected.state)) {
    return {
      ...projected,
      disabledSource: projected.disabledSource ?? "none",
      unknownMethods: projected.unknownMethods ?? [],
    };
  }

  return deriveSigninState({
    applicationDisableSignin: application?.disableSignin === true,
    signinMethods: application?.signinMethods ?? [],
  });
}

/** 是否渲染口令表单（口令 Tab、密码输入、密码类提示）。 */
export function isPasswordFormVisible(state: SigninStateProjection): boolean {
  return state.state !== "disabled" && state.passwordAllowed;
}

/** 是否进入停用态（展示停用提示，不渲染登录表单）。 */
export function isSigninDisabled(state: SigninStateProjection): boolean {
  return state.state === "disabled";
}
