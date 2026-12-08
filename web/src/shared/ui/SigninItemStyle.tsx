import type { ReactNode } from "react";
import {
  isCustomSigninItem,
  LOGIN_SHELL_CSS_SCOPE,
  type SigninItemConfig,
} from "@/shared/lib/auth-signin-items";
import { sanitizeCss } from "@/shared/lib/dom-purify";

/**
 * 登录项级样式：净化后按登录壳作用域注入，真实页与界面定制预览共用同一实现，
 * 避免「预览里的样式行为」与「线上页面」出现两套规则。
 * 自定义登录项的样式由其自身 HTML 承载，这里不重复注入。
 */
export function renderSigninItemCss(item: SigninItemConfig): ReactNode {
  if (!item.customCss?.trim() || isCustomSigninItem(item)) {
    return null;
  }

  return (
    <style
      dangerouslySetInnerHTML={{ __html: sanitizeCss(item.customCss, LOGIN_SHELL_CSS_SCOPE) }}
    />
  );
}
