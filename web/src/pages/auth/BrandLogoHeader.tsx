import {
  getSigninItems,
  isSigninItemShown,
  type SigninItemConfig,
} from "@/shared/lib/auth-signin-items";
import { renderSigninItemCss } from "@/shared/ui/SigninItemStyle";
import { HeaderSigninItem } from "./LoginAuxiliarySigninItems";

type BrandLogoHeaderProps = {
  /** 应用登录项配置：Logo 项的 visible/rule 同时管住注册页的品牌标识。 */
  signinItems?: SigninItemConfig[] | null;
  logoAlt: string;
  logoUrl?: string | null;
};

/**
 * 注册页品牌头。
 *
 * 注册页过去完全不渲染应用 Logo，导致「界面定制 → 登录项 → Logo」只对登录页生效。
 * 这里复用登录页的同一个 Logo 分支（HeaderSigninItem），配置来源、可见性判定、
 * 项级样式与登录页保持一致；注册流程没有返回/语言切换落点，因此只取 Logo 一项。
 */
export function BrandLogoHeader({ signinItems, logoAlt, logoUrl }: BrandLogoHeaderProps) {
  const logoItem = getSigninItems(signinItems ? { signinItems } : null).find(
    (item) => item.name === "Logo",
  );
  if (!logoItem || !isSigninItemShown(logoItem)) {
    return null;
  }

  return (
    <HeaderSigninItem
      availableLanguages={[]}
      item={logoItem}
      itemKey="signup-brand-logo"
      logoAlt={logoAlt}
      logoUrl={logoUrl}
      onBack={() => {
        window.history.back();
      }}
      onChangeLanguage={() => undefined}
      preferredLanguage=""
      renderSigninItemCss={renderSigninItemCss}
    />
  );
}
