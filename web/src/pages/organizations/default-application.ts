// 组织列表的默认应用单元格：优先显示后端 JOIN 出的应用名，名称不可见时（缺权限
// 或应用已删除）回退到原始 id，并把 id 放进 title 供管理员辨认与复制。
export function defaultApplicationLabel(
  applicationId: string | undefined,
  applicationName?: string,
): { label: string; title: string } | null {
  const id = applicationId?.trim();
  if (!id) return null;
  return { label: applicationName?.trim() || id, title: id };
}
