import { QuestionCircleOutlined } from "@ant-design/icons";
import { Button, Dropdown, Tooltip } from "antd";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";

import { useSessionStore } from "@/features/session/session-store";
import { GuidedTour, hasTourCompleted, resetTour } from "@/shared/ui/GuidedTour";

import { ADMIN_TOUR_ID, MEMBER_TOUR_ID, buildAdminSteps, buildMemberSteps } from "./tour-steps";
import { useOnboardingProgress } from "./useOnboardingProgress";

/**
 * 顶栏“配置引导”入口 + 受控 GuidedTour（S4/P0-2）。
 *
 * - 管理员（会话 isAdmin）走 console-admin-v1 六步，其余身份走 console-member-v1。
 * - 首次见到该 tourId 自动播放；关闭/完成由 GuidedTour 写入既有 localStorage
 *   键 `guliangiam-tour-completed`（仅“不再提示”语义，不跨设备）。
 * - 完成态芯片全部来自 useOnboardingProgress 的真实列表/详情数据。
 * - 顶栏帮助菜单可随时 resetTour 后重放。
 */
export function ConsoleOnboardingTour() {
  const { t } = useTranslation("common");
  const navigate = useNavigate();
  const account = useSessionStore((state) => state.account);
  const progress = useOnboardingProgress();

  const isAdmin = account?.isAdmin === true;
  const tourId = isAdmin ? ADMIN_TOUR_ID : MEMBER_TOUR_ID;

  // 首次访问（当前浏览器未完成/未关闭过该 tourId）自动打开。
  // 惰性初始化避免在 effect 中同步 setState；AppShell 仅在 account 就绪后渲染本组件，
  // 因此首帧 tourId 已稳定，会话生命周期内身份不会切换。
  const [open, setOpen] = useState(() => !hasTourCompleted(tourId));

  const handleNavigate = (to: string) => {
    setOpen(false);
    navigate(to);
  };

  // 步骤是轻量 React 节点，直接随渲染重建，保证状态芯片与 i18n 即时刷新。
  const steps = isAdmin
    ? buildAdminSteps(t, progress, handleNavigate)
    : buildMemberSteps(t, progress, handleNavigate);

  const handleReplay = () => {
    resetTour(tourId);
    setOpen(true);
  };

  const helpLabel = t("onboarding.helpLabel");

  return (
    <>
      <Dropdown
        trigger={["click"]}
        menu={{
          items: [
            {
              key: "replay",
              label: t("onboarding.replay"),
              "data-testid": "onboarding-replay",
            } as { key: string; label: string; "data-testid": string },
          ],
          onClick: ({ key }) => {
            if (key === "replay") handleReplay();
          },
        }}
      >
        <Tooltip title={helpLabel}>
          <Button
            type="text"
            icon={<QuestionCircleOutlined />}
            aria-label={helpLabel}
            data-testid="onboarding-help"
          />
        </Tooltip>
      </Dropdown>
      <GuidedTour tourId={tourId} steps={steps} open={open} onOpenChange={setOpen} />
    </>
  );
}
