import { useQuery, type UseQueryResult } from "@tanstack/react-query";
import { useSessionStore } from "@/features/session/session-store";
import { usePermissions } from "@/shared/hooks/usePermissions";
import { queryKeys } from "@/shared/api/query-keys";
import { getOrganization } from "@/shared/api/iam";
import { getProvidersPaginated } from "@/shared/api/iam/provider-extended";
import { getInvitationsPaginated } from "@/shared/api/iam/invitation";
import { getIamNotificationProvidersPaginated } from "@/shared/api/iam/notification-provider";

/**
 * Per-step completion state for the console onboarding tours (P0-2).
 *
 * - `done` / `todo` are derived ONLY from real list/detail data. Merely clicking
 *   "next" in the tour never marks a step complete.
 * - `forbidden` means the current identity lacks the read permission for the
 *   backing resource; the tour renders a contact-administrator note instead of
 *   a deep link that would land on a 403 page.
 * - `undefined` means the read is in flight; the chip renders a spinner.
 */
export type OnboardingStepStatus = "done" | "todo" | "forbidden";
export type OnboardingStepState = OnboardingStepStatus | undefined;

export type OnboardingProgress = {
  isAdmin: boolean;
  /** True while any permission-visible backing query is first loading. */
  isLoading: boolean;
  organizationStatus: OnboardingStepState;
  providerStatus: OnboardingStepState;
  invitationStatus: OnboardingStepState;
  notificationStatus: OnboardingStepState;
  profileStatus: OnboardingStepState;
  refetchAll: () => void;
};

function countStatus(canRead: boolean, query: UseQueryResult<number>): OnboardingStepState {
  if (!canRead) return "forbidden";
  if (query.isLoading || query.data === undefined) return undefined;
  return query.data > 0 ? "done" : "todo";
}

/**
 * Reads at most four existing list/detail endpoints (pageSize=1 totals plus the
 * organization detail) to decide tour completion. No BFF aggregation and no
 * new preference table: dismissal stays in the existing GuidedTour localStorage.
 */
export function useOnboardingProgress(): OnboardingProgress {
  const account = useSessionStore((state) => state.account);
  const organization = useSessionStore((state) => state.organization);
  const { hasAction } = usePermissions();

  const isAdmin = account?.isAdmin === true;
  const orgId = organization?.id ?? account?.organization?.id ?? "";

  const canReadOrganization = hasAction("organizations:read");
  const canReadProvider = hasAction("provider:read");
  const canReadInvitation = hasAction("invitation:read");
  const canReadNotificationProvider = hasAction("notification-provider:read");

  const organizationQuery = useQuery({
    queryKey: queryKeys.organizations.detail(orgId),
    queryFn: () => getOrganization(orgId),
    enabled: canReadOrganization && orgId !== "",
    staleTime: 60_000,
  });

  const providerCountQuery = useQuery({
    queryKey: ["onboarding", "provider-count", orgId],
    queryFn: async () =>
      (await getProvidersPaginated({ page: 1, pageSize: 1, organizationId: orgId || undefined }))
        .total,
    enabled: canReadProvider,
    staleTime: 60_000,
  });

  const invitationCountQuery = useQuery({
    queryKey: ["onboarding", "invitation-count", orgId],
    queryFn: async () =>
      (await getInvitationsPaginated({ page: 1, pageSize: 1, organizationId: orgId || undefined }))
        .total,
    enabled: canReadInvitation,
    staleTime: 60_000,
  });

  const notificationProviderCountQuery = useQuery({
    queryKey: ["onboarding", "notification-provider-count", orgId],
    queryFn: async () =>
      (
        await getIamNotificationProvidersPaginated({
          page: 1,
          pageSize: 1,
          organizationId: orgId || undefined,
        })
      ).total,
    enabled: canReadNotificationProvider,
    staleTime: 60_000,
  });

  const organizationStatus: OnboardingStepState = !canReadOrganization
    ? "forbidden"
    : organizationQuery.isLoading || organizationQuery.data === undefined
      ? undefined
      : organizationQuery.data.displayName?.trim()
        ? "done"
        : "todo";

  const profileStatus: OnboardingStepState = account?.displayName?.trim() ? "done" : "todo";

  return {
    isAdmin,
    isLoading:
      organizationQuery.isLoading ||
      providerCountQuery.isLoading ||
      invitationCountQuery.isLoading ||
      notificationProviderCountQuery.isLoading,
    organizationStatus,
    providerStatus: countStatus(canReadProvider, providerCountQuery),
    invitationStatus: countStatus(canReadInvitation, invitationCountQuery),
    notificationStatus: countStatus(canReadNotificationProvider, notificationProviderCountQuery),
    profileStatus,
    refetchAll: () => {
      void organizationQuery.refetch();
      void providerCountQuery.refetch();
      void invitationCountQuery.refetch();
      void notificationProviderCountQuery.refetch();
    },
  };
}
