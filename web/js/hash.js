// CRC32 (used by the dependency-free ZIP writer) and SHA-256 content hashing
// with an explicit safe-degradation path when Web Crypto is unavailable.

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) {
      c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    }
    table[n] = c >>> 0;
  }
  return table;
})();

export function crc32(bytes) {
  let crc = 0xffffffff;
  for (let i = 0; i < bytes.length; i++) {
    crc = CRC_TABLE[(crc ^ bytes[i]) & 0xff] ^ (crc >>> 8);
  }
  return (crc ^ 0xffffffff) >>> 0;
}

export function toBytes(input) {
  if (input instanceof Uint8Array) return input;
  if (input instanceof ArrayBuffer) return new Uint8Array(input);
  if (ArrayBuffer.isView(input)) {
    return new Uint8Array(input.buffer, input.byteOffset, input.byteLength);
  }
  return new TextEncoder().encode(String(input));
}

export async function sha256(input) {
  const bytes = toBytes(input);
  const cryptoApi = globalThis.crypto;
  if (!cryptoApi || typeof cryptoApi.subtle?.digest !== 'function') {
	return { algorithm: 'sha256', degraded: true, value: legacyFingerprint(bytes) };
  }
  try {
    const digest = await cryptoApi.subtle.digest('SHA-256', bytes);
    return {
      algorithm: 'sha256',
      degraded: false,
      value: Array.from(new Uint8Array(digest))
        .map((b) => b.toString(16).padStart(2, '0')).join(''),
    };
  } catch {
    return { algorithm: 'sha256', degraded: true, value: legacyFingerprint(bytes) };
  }
}

// Deterministic non-cryptographic fallback so offline validation still produces
// stable per-file fingerprints on unsupported runtimes.
function legacyFingerprint(bytes) {
  let h1 = 0xdeadbeef;
  let h2 = 0x41c6ce57;
  for (let i = 0; i < bytes.length; i++) {
    h1 = Math.imul(h1 ^ bytes[i], 2654435761);
    h2 = Math.imul(h2 ^ bytes[i], 1597334677);
  }
  h1 = Math.imul(h1 ^ (h1 >>> 16), 2246822507) ^
       Math.imul(h2 ^ (h2 >>> 13), 3266489909);
  h2 = Math.imul(h2 ^ (h2 >>> 16), 2246822507) ^
       Math.imul(h1 ^ (h1 >>> 13), 3266489909);
  const combined = (BigInt(h2 >>> 0) << 32n) | BigInt(h1 >>> 0);
  return `legacy:${combined.toString(16).padStart(16, '0')}:${bytes.length}`;
}
