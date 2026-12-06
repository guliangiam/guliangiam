import { useSearchParams } from "react-router-dom";

export type OrganizationScopedDeleteKey = {
  id: string;
  organizationId?: string;
};

export function toOrganizationScopedDeleteKey(record: {
  id: string;
  organizationId?: string;
}): OrganizationScopedDeleteKey {
  return { id: record.id, organizationId: record.organizationId };
}

/**
 * Target organization carried by cross-tenant list → detail links.
 *
 * The value is advisory: `TrustedOrganizationID` honours it only for platform
 * administrators and otherwise derives the tenant from the authenticated
 * session. Returning undefined for ordinary detail URLs preserves the existing
 * same-tenant request shape.
 */
export function useTargetOrganizationId(): string | undefined {
  const [searchParams] = useSearchParams();
  return searchParams.get("organizationId")?.trim() || undefined;
}
