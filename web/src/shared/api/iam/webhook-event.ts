import {
  iamList,
  iamGet,
  iamDelete,
  iamPostRaw,
  type IamListParams,
  iamListWithPagination,
  withOrgQuery,
} from "./client";
import { WEBHOOK_EVENT_BY_ID, WEBHOOK_EVENTS, WEBHOOK_EVENT_REPLAY } from "@/shared/api/paths";

// ─────────────────────────────────────────────
// Webhook Events
// ─────────────────────────────────────────────
export type IamWebhookEventItem = {
  id: string;
  organizationId: string;
  webhookId: string;
  eventType: string;
  status: string;
  createdAt: string;
  updatedAt: string;
  payload?: unknown;
  responseBody?: string;
};
export type IamWebhookEventDetail = IamWebhookEventItem & {
  payload: Record<string, unknown>;
  responseCode: number;
  responseBody: string;
  deliveredAt: string;
  failedAt: string;
  failureReason: string;
  nextRetryAt: string;
  retryCount: number;
};

function withEventTypeSearch(params?: IamListParams): IamListParams | undefined {
  if (!params?.search) return params;
  const { search: _search, ...rest } = params;
  return { ...rest, filters: { ...params.filters, eventType: params.search } };
}

export const getIamWebhookEvents = (
  webhookId: string,
  params?: IamListParams,
  organizationId?: string,
) =>
  iamList<IamWebhookEventItem>(
    withOrgQuery(WEBHOOK_EVENTS(webhookId), organizationId),
    withEventTypeSearch(params),
  );
export const getIamWebhookEvent = (eventId: string) =>
  iamGet<IamWebhookEventDetail>(`${WEBHOOK_EVENT_BY_ID(eventId)}`);
export const deleteIamWebhookEvent = (eventId: string, organizationId?: string) =>
  iamDelete(withOrgQuery(WEBHOOK_EVENT_BY_ID(eventId), organizationId));
export const replayIamWebhookEvent = (eventId: string, organizationId?: string) =>
  iamPostRaw(withOrgQuery(WEBHOOK_EVENT_REPLAY(eventId), organizationId));

export const getIamWebhookEventsPaginated = (webhookId: string, params?: IamListParams) =>
  iamListWithPagination<IamWebhookEventItem>(
    WEBHOOK_EVENTS(webhookId),
    withEventTypeSearch(params),
  );
