// RFC 9562 UUIDv7：48 位 unix 毫秒前缀 + 74 位随机位。服务端 Idempotency-Key
// 只接受规范 UUIDv7 或 ULID（ADR-018），crypto.randomUUID() 的 v4 会被 422 拒绝。
export function uuidv7(): string {
  const bytes = new Uint8Array(16);
  globalThis.crypto.getRandomValues(bytes);
  const timestamp = BigInt(Date.now());
  for (let i = 0; i < 6; i += 1) {
    bytes[i] = Number((timestamp >> BigInt(40 - 8 * i)) & 0xffn);
  }
  bytes[6] = (bytes[6] & 0x0f) | 0x70;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}
