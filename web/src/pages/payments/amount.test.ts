import { describe, expect, it } from "vitest";
import { formatPaymentAmount, paymentAmountNumber } from "./amount";

describe("payment amount decimal handling", () => {
  it.each([
    [1.005, "1.01"],
    [2.675, "2.68"],
    [12.345, "12.35"],
    [0.0049, "0.00"],
    [-1.005, "-1.01"],
    [9999999999.9999, "10000000000.00"],
  ])("rounds %s without binary floating point error", (value, expected) => {
    expect(formatPaymentAmount(value)).toBe(expected);
  });

  it("accepts the database's four decimal places", () => {
    expect(paymentAmountNumber(12.3456)).toBe(12.3456);
  });

  it.each([
    ["NaN", "invalid payment amount"],
    ["Infinity", "invalid payment amount"],
    ["-Infinity", "invalid payment amount"],
    ["0.00001", "more than four decimal places"],
    ["10000000000", "safe JSON range"],
  ])("rejects unsafe or over-precision amount %s", (value, message) => {
    expect(() => paymentAmountNumber(value)).toThrow(message);
  });
});
