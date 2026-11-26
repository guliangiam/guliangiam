// 非安全上下文（如 http 内网 IP）下 navigator.clipboard 为 undefined，
// 直接取属性会同步抛 TypeError，所以判定与调用都收在这里。
export async function copyText(text: string): Promise<boolean> {
  const clipboard = navigator.clipboard;
  if (!clipboard?.writeText) return false;
  try {
    await clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

export async function readClipboardText(): Promise<string | null> {
  const clipboard = navigator.clipboard;
  if (!clipboard?.readText) return null;
  try {
    return await clipboard.readText();
  } catch {
    return null;
  }
}
