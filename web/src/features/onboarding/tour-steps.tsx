import type { TFunction } from "i18next";

import type { GuidedTourStep } from "@/shared/ui/GuidedTour";

import { TourStepBody } from "./TourStepBody";
import type { OnboardingProgress } from "./useOnboardingProgress";

/** 管理员引导 tourId（完成态按 tourId 分别持久化在 localStorage）。 */
export const ADMIN_TOUR_ID = "console-admin-v1";
/** 普通成员引导 tourId。 */
export const MEMBER_TOUR_ID = "console-member-v1";

type NavigateHandler = (to: string) => void;

/**
 * 管理员六步引导（S4/P0-2）。
 *
 * 步骤顺序即 P0 首跑闭环：组织资料 → 身份源 → 登录注册策略 →
 * 邀请成员 → 通知通道。每步只放真实存在的路由与动作；
 * 无独立完成判定端点的步骤（策略）不展示状态芯片；
 * 无权限的步骤由 TourStepBody 降级为“联系管理员”，不渲染必 403 的 CTA。
 */
export function buildAdminSteps(
  t: TFunction,
  progress: OnboardingProgress,
  onNavigate?: NavigateHandler,
): GuidedTourStep[] {
  const contactAdmin = t("emptyState.contactAdmin");
  return [
    {
      title: t("onboarding.admin.welcomeTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.admin.welcomeBody")}
          showStatus={false}
          footnote={t("onboarding.browserNote")}
        />
      ),
    },
    {
      title: t("onboarding.admin.organizationTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.admin.organizationBody")}
          status={progress.organizationStatus}
          ctaTo="/settings"
          ctaLabel={t("onboarding.admin.organizationCta")}
          forbiddenNote={contactAdmin}
          onNavigate={onNavigate}
        />
      ),
    },
    {
      title: t("onboarding.admin.providerTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.admin.providerBody")}
          status={progress.providerStatus}
          ctaTo="/providers"
          ctaLabel={t("onboarding.admin.providerCta")}
          forbiddenNote={contactAdmin}
          onNavigate={onNavigate}
        />
      ),
    },
    {
      title: t("onboarding.admin.policyTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.admin.policyBody")}
          showStatus={false}
          ctaTo="/settings#settings-section-security"
          ctaLabel={t("onboarding.admin.policyCta")}
          onNavigate={onNavigate}
        />
      ),
    },
    {
      title: t("onboarding.admin.invitationTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.admin.invitationBody")}
          status={progress.invitationStatus}
          ctaTo="/invitations/new"
          ctaLabel={t("onboarding.admin.invitationCta")}
          forbiddenNote={contactAdmin}
          onNavigate={onNavigate}
        />
      ),
    },
    {
      title: t("onboarding.admin.notificationTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.admin.notificationBody")}
          status={progress.notificationStatus}
          ctaTo="/providers?category=Notification"
          ctaLabel={t("onboarding.admin.notificationCta")}
          forbiddenNote={contactAdmin}
          onNavigate={onNavigate}
        />
      ),
    },
  ];
}

/**
 * 成员引导：只包含本期已交付、且不依赖管理员写权限的动作
 * （个人资料、MFA/Passkey 入口）。管理员配置类动作不放入成员路径。
 */
export function buildMemberSteps(
  t: TFunction,
  progress: OnboardingProgress,
  onNavigate?: NavigateHandler,
): GuidedTourStep[] {
  return [
    {
      title: t("onboarding.member.welcomeTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.member.welcomeBody")}
          showStatus={false}
          footnote={t("onboarding.browserNote")}
        />
      ),
    },
    {
      title: t("onboarding.member.profileTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.member.profileBody")}
          status={progress.profileStatus}
          ctaTo="/account"
          ctaLabel={t("onboarding.member.profileCta")}
          onNavigate={onNavigate}
        />
      ),
    },
    {
      title: t("onboarding.member.securityTitle"),
      description: (
        <TourStepBody
          body={t("onboarding.member.securityBody")}
          showStatus={false}
          ctaTo="/mfa/setup"
          ctaLabel={t("onboarding.member.securityCta")}
          onNavigate={onNavigate}
        />
      ),
    },
  ];
}
