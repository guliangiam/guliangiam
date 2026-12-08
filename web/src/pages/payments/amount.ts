const AMOUNT_SCALE = 10_000n;
const MAX_AMOUNT_UNITS = 9_999_999_999_999n;

type DecimalParts = {
  negative: boolean;
  units: bigint;
};

function decimalParts(value: number | string): DecimalParts {
  const text = String(value).trim();
  const match = /^([+-]?)(\d+)(?:\.(\d*))?(?:e([+-]?\d+))?$/i.exec(text);
  if (!match) throw new Error("invalid payment amount");

  const exponent = Number(match[4] ?? 0);
  if (!Number.isSafeInteger(exponent) || Math.abs(exponent) > 100) {
    throw new Error("invalid payment amount exponent");
  }

  let digits = `${match[2]}${match[3] ?? ""}`.replace(/^0+(?=\d)/, "");
  let scale = (match[3]?.length ?? 0) - exponent;
  while (scale > 0 && digits.endsWith("0")) {
    digits = digits.slice(0, -1);
    scale -= 1;
  }
  if (scale < 0) {
    digits += "0".repeat(-scale);
    scale = 0;
  }
  if (scale > 4) throw new Error("payment amount has more than four decimal places");

  const negative = match[1] === "-" && digits !== "0";
  const coefficient = BigInt(digits || "0");
  const units = coefficient * 10n ** BigInt(4 - scale);
  return { negative, units };
}

/** Format major currency units with decimal half-up rounding, never binary toFixed. */
export function formatPaymentAmount(value: number | string): string {
  const { negative, units } = decimalParts(value);
  const absolute = units;
  let rounded = absolute / 100n;
  if (absolute % 100n >= 50n) rounded += 1n;
  const whole = rounded / 100n;
  const fraction = (rounded % 100n).toString().padStart(2, "0");
  return `${negative && rounded !== 0n ? "-" : ""}${whole}.${fraction}`;
}

/** Validate form input before converting it back to the legacy numeric wire shape. */
export function paymentAmountNumber(value: number | string | null | undefined): number | undefined {
  if (value === null || value === undefined || value === "") return undefined;
  const { negative, units } = decimalParts(value);
  if (negative) throw new Error("payment amount must be non-negative");
  if (units > MAX_AMOUNT_UNITS) throw new Error("payment amount exceeds the safe JSON range");
  const result = Number(units) / Number(AMOUNT_SCALE);
  return result;
}
