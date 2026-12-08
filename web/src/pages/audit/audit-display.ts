export type AuditDisplayIdentity = {
  id?: string | null;
  name?: string | null;
};

export function auditDisplayName(
  identity: AuditDisplayIdentity,
  fallbackNames?: ReadonlyMap<string, string>,
): { label: string; id: string } {
  const id = identity.id ?? "";
  return { label: identity.name || (id ? fallbackNames?.get(id) || id : "-"), id };
}
