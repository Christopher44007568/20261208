// Minimal ZIP reader/writer using the STORE method (no compression) plus
// CRC32 integrity fields. Sufficient for deterministic offline export
// packages and for test-side verification of every written entry.

import { crc32, toBytes } from './hash.js';

const LOCAL_SIG = 0x04034b50;
const CENTRAL_SIG = 0x02014b50;
const EOCD_SIG = 0x06054b50;

export function writeZip(entries) {
  const chunks = [];
  const central = [];
  let offset = 0;

  for (const entry of normalizeEntries(entries)) {
    const nameBytes = new TextEncoder().encode(entry.path);
    const data = toBytes(entry.bytes);
    const crc = crc32(data);
    const local = buildLocalHeader(nameBytes, data.length, crc);
    chunks.push(local, nameBytes, data);

    central.push(buildCentralRecord(nameBytes, data.length, crc, offset));
    offset += local.length + nameBytes.length + data.length;
  }

  const centralStart = offset;
  let centralSize = 0;
  for (const record of central) {
    chunks.push(record);
    centralSize += record.length;
  }
  const eocd = buildEocd(central.length, centralSize, centralStart);
  chunks.push(eocd);
  return concat(chunks);
}

function normalizeEntries(entries) {
  return entries
    .map((entry) => ({
      path: String(entry.path).replace(/^\/+/, ''),
      bytes: toBytes(entry.bytes),
    }))
    .sort((a, b) => a.path.localeCompare(b.path));
}

function buildLocalHeader(name, size, crc) {
  const buffer = new ArrayBuffer(30);
  const view = new DataView(buffer);
  view.setUint32(0, LOCAL_SIG, true);
  view.setUint16(4, 20, true);
  view.setUint16(6, 0, true);
  view.setUint16(8, 0, true); // STORE
  view.setUint16(10, 0, true); // mod time
  view.setUint16(12, 0, true); // mod date
  view.setUint32(14, crc, true);
  view.setUint32(18, size, true);
  view.setUint32(22, size, true);
  view.setUint16(26, name.length, true);
  view.setUint16(28, 0, true);
  return new Uint8Array(buffer);
}

function buildCentralRecord(name, size, crc, offset) {
  const buffer = new ArrayBuffer(46);
  const view = new DataView(buffer);
  view.setUint32(0, CENTRAL_SIG, true);
  view.setUint16(4, 20, true);
  view.setUint16(6, 20, true);
  view.setUint16(8, 0, true);
  view.setUint16(10, 0, true); // STORE
  view.setUint16(12, 0, true);
  view.setUint16(14, 0, true);
  view.setUint32(16, crc, true);
  view.setUint32(20, size, true);
  view.setUint32(24, size, true);
  view.setUint16(28, name.length, true);
  view.setUint32(42, offset, true);
  return concat([new Uint8Array(buffer), name]);
}

function buildEocd(count, centralSize, centralStart) {
  const buffer = new ArrayBuffer(22);
  const view = new DataView(buffer);
  view.setUint32(0, EOCD_SIG, true);
  view.setUint16(8, count, true);
  view.setUint16(10, count, true);
  view.setUint32(12, centralSize, true);
  view.setUint32(16, centralStart, true);
  return new Uint8Array(buffer);
}

function concat(parts) {
  const total = parts.reduce((sum, part) => sum + part.length, 0);
  const out = new Uint8Array(total);
  let cursor = 0;
  for (const part of parts) {
    out.set(part, cursor);
    cursor += part.length;
  }
  return out;
}

// readZip parses the central directory and verifies each entry's CRC32.
export function readZip(bytes) {
  const data = toBytes(bytes);
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  const eocd = findEocd(data);
  if (eocd < 0) throw new Error('invalid zip: end-of-central-directory missing');

  const count = view.getUint16(eocd + 10, true);
  let cursor = view.getUint32(eocd + 16, true);
  const entries = [];

  for (let i = 0; i < count; i++) {
    if (view.getUint32(cursor, true) !== CENTRAL_SIG) {
      throw new Error('invalid zip: bad central directory signature');
    }
    const method = view.getUint16(cursor + 10, true);
    const crc = view.getUint32(cursor + 16, true);
    const size = view.getUint32(cursor + 24, true);
    const nameLen = view.getUint16(cursor + 28, true);
    const extraLen = view.getUint16(cursor + 30, true);
    const commentLen = view.getUint16(cursor + 32, true);
    const localOffset = view.getUint32(cursor + 42, true);
    const name = new TextDecoder().decode(
      data.subarray(cursor + 46, cursor + 46 + nameLen));

    const localNameLen = view.getUint16(localOffset + 26, true);
    const localExtraLen = view.getUint16(localOffset + 28, true);
    const dataStart = localOffset + 30 + localNameLen + localExtraLen;
    const payload = data.subarray(dataStart, dataStart + size);
    if (method !== 0) throw new Error(`unsupported compression for ${name}`);
    if (crc32(payload) !== crc) {
      throw new Error(`CRC mismatch for ${name}`);
    }
    entries.push({ path: name, bytes: new Uint8Array(payload), crc, size });
    cursor += 46 + nameLen + extraLen + commentLen;
  }
  return entries;
}

function findEocd(data) {
  for (let i = data.length - 22; i >= 0; i--) {
    if (data[i] === 0x50 && data[i + 1] === 0x4b &&
        data[i + 2] === 0x05 && data[i + 3] === 0x06) {
      return i;
    }
  }
  return -1;
}
