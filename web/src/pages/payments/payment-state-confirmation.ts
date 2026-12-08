const SETTLEMENT_STATES = new Set(["succeeded", "refunded", "partially_refunded"]);

/** 手工把支付推进到收款/退款语义前必须二次确认；保持原状态的普通保存不打扰。 */
export function requiresPaymentStateConfirmation(current: string, next: string): boolean {
  return current !== next && SETTLEMENT_STATES.has(next);
}
