import { describe, expect, it } from "vitest";
import { requiresPaymentStateConfirmation } from "./payment-state-confirmation";

describe("requiresPaymentStateConfirmation", () => {
  it.each(["succeeded", "refunded", "partially_refunded"])(
    "requires confirmation before entering %s",
    (next) => {
      expect(requiresPaymentStateConfirmation("processing", next)).toBe(true);
    },
  );

  it("does not ask again when the dangerous state is unchanged", () => {
    expect(requiresPaymentStateConfirmation("succeeded", "succeeded")).toBe(false);
  });

  it("does not treat ordinary edits or failed states as settlement", () => {
    expect(requiresPaymentStateConfirmation("created", "created")).toBe(false);
    expect(requiresPaymentStateConfirmation("processing", "failed")).toBe(false);
  });
});
