export type SyncerSyncOutcome = {
  failedUsers?: number;
  failedGroups?: number;
  errors?: string[];
};

export type SyncerRunOutcome = {
  userSync?: SyncerSyncOutcome;
  groupSync?: SyncerSyncOutcome;
};

export function summarizeSyncerRun(outcome: SyncerRunOutcome | undefined) {
  const results = [outcome?.userSync, outcome?.groupSync];
  const failed = results.reduce(
    (total, item) => total + (item?.failedUsers ?? 0) + (item?.failedGroups ?? 0),
    0,
  );
  const errors = results.flatMap((item) => item?.errors ?? []).slice(0, 3);
  return { failed, errors, partial: failed > 0 || errors.length > 0 };
}
