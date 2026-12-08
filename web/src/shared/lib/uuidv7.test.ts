import { describe, expect, it } from "vitest";
import { uuidv7 } from "./uuidv7";

// 后端只接受规范 UUIDv7（36 位，version=7，RFC 4122 variant）或 ULID 作为
// Idempotency-Key（ADR-018）。crypto.randomUUID() 是 v4，会被服务端 422 拒绝。
const CANONICAL_V7 = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

describe("uuidv7", () => {
  it("produces canonical UUIDv7 strings", () => {
    expect(uuidv7()).toMatch(CANONICAL_V7);
  });

  it("encodes the current millisecond in the 48-bit prefix", () => {
    const before = Date.now();
    const id = uuidv7();
    const after = Date.now();
    const ts = Number(BigInt(`0x${id.replaceAll("-", "").slice(0, 12)}`));
    expect(ts).toBeGreaterThanOrEqual(before);
    expect(ts).toBeLessThanOrEqual(after);
  });

  it("never repeats a key across calls", () => {
    const ids = new Set(Array.from({ length: 500 }, () => uuidv7()));
    expect(ids.size).toBe(500);
  });

  it("keeps the timestamp prefix monotonic", () => {
    const prefix = (id: string) => Number(BigInt(`0x${id.replaceAll("-", "").slice(0, 12)}`));
    const ids = Array.from({ length: 50 }, () => uuidv7());
    expect(ids.every((id, i) => i === 0 || prefix(id) >= prefix(ids[i - 1]))).toBe(true);
  });
});
