import { StreamView } from '../models';

const FORMAT = 'icetray-bundle'
const VERSION = 1

export interface BundleData {
  streams: Array<{
    id: string
    name: string
    url: string
    image?: string
    group?: string
  }>
  autoplay?: boolean
  volume?: number
}

interface ZipEntry {
  name: string
  body: Uint8Array
}

export async function writeBundle(streams: StreamView[], autoplay: boolean, volume: number): Promise<Blob> {
  const portable: BundleData['streams'] = []
  const files: ZipEntry[] = []

  for (const stream of streams) {
    const entry: BundleData['streams'][number] = {
      id: stream.id,
      name: stream.name,
      url: stream.url,
      group: stream.group || undefined,
    }
    if (stream.imageData) {
      const image = dataUrlBytes(stream.imageData)
      if (image) {
        const filename = `${stream.id}${extensionFor(image.mime)}`
        entry.image = filename
        files.push({ name: `images/${filename}`, body: image.bytes })
      }
    }
    portable.push(entry)
  }

  const data: BundleData = { streams: portable, autoplay, volume }
  const entries: ZipEntry[] = [
    { name: 'manifest.json', body: jsonBytes({ format: FORMAT, version: VERSION }) },
    { name: 'data.json', body: jsonBytes(data) },
    ...files,
  ]
  return new Blob([toArrayBuffer(zipStored(entries))], { type: 'application/zip' })
}

export async function readBundle(file: Blob): Promise<{
  streams: StreamView[]
  autoplay: boolean
  volume?: number
}> {
  const bytes = new Uint8Array(await file.arrayBuffer())
  const entries = await unzip(bytes)
  const manifestRaw = entries.get('manifest.json')
  const dataRaw = entries.get('data.json')
  if (!manifestRaw || !dataRaw) throw new Error('Choose an IceTray backup zip.')

  const manifest = JSON.parse(new TextDecoder().decode(manifestRaw)) as { format?: string; version?: number }
  if (manifest.format !== FORMAT || manifest.version !== VERSION) {
    throw new Error('Unsupported IceTray backup.')
  }

  const data = JSON.parse(new TextDecoder().decode(dataRaw)) as BundleData
  if (!Array.isArray(data.streams) || data.streams.length === 0) {
    throw new Error('Backup contains no streams.')
  }

  const streams: StreamView[] = []
  for (const stream of data.streams) {
    if (!stream || typeof stream.id !== 'string' || typeof stream.name !== 'string' || typeof stream.url !== 'string') {
      continue
    }
    const view: StreamView = { id: stream.id, name: stream.name, url: stream.url }
    if (typeof stream.group === 'string') view.group = stream.group
    if (stream.image) {
      const base = stream.image.split('/').pop() ?? stream.image
      const image = entries.get(`images/${base}`)
      if (image) view.imageData = bytesToDataUrl(image, mimeFor(base))
    }
    streams.push(view)
  }
  if (streams.length === 0) throw new Error('Backup contains no streams.')

  return {
    streams,
    autoplay: data.autoplay === true,
    volume: typeof data.volume === 'number' ? data.volume : undefined,
  }
}

function jsonBytes(value: unknown): Uint8Array {
  return new TextEncoder().encode(JSON.stringify(value, null, 2) + '\n')
}

function dataUrlBytes(value: string): { mime: string; bytes: Uint8Array } | null {
  const match = /^data:([^;,]+);base64,(.+)$/.exec(value)
  if (!match) return null
  const binary = atob(match[2])
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
  return { mime: match[1], bytes }
}

function bytesToDataUrl(bytes: Uint8Array, mime: string): string {
  let binary = ''
  const chunk = 0x8000
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk))
  }
  return `data:${mime};base64,${btoa(binary)}`
}

function extensionFor(mime: string): string {
  if (mime === 'image/jpeg') return '.jpg'
  if (mime === 'image/webp') return '.webp'
  return '.png'
}

function mimeFor(name: string): string {
  const lower = name.toLowerCase()
  if (lower.endsWith('.jpg') || lower.endsWith('.jpeg')) return 'image/jpeg'
  if (lower.endsWith('.webp')) return 'image/webp'
  return 'image/png'
}

function zipStored(entries: ZipEntry[]): Uint8Array {
  const parts: Uint8Array[] = []
  const central: Uint8Array[] = []
  let offset = 0

  for (const entry of entries) {
    const name = new TextEncoder().encode(entry.name)
    const crc = crc32(entry.body)
    const local = new DataView(new ArrayBuffer(30))
    local.setUint32(0, 0x04034b50, true)
    local.setUint16(4, 20, true)
    local.setUint16(8, 0, true)
    local.setUint32(14, crc, true)
    local.setUint32(18, entry.body.length, true)
    local.setUint32(22, entry.body.length, true)
    local.setUint16(26, name.length, true)
    parts.push(new Uint8Array(local.buffer), name, entry.body)

    const header = new DataView(new ArrayBuffer(46))
    header.setUint32(0, 0x02014b50, true)
    header.setUint16(4, 20, true)
    header.setUint16(6, 20, true)
    header.setUint32(16, crc, true)
    header.setUint32(20, entry.body.length, true)
    header.setUint32(24, entry.body.length, true)
    header.setUint16(28, name.length, true)
    header.setUint32(42, offset, true)
    central.push(new Uint8Array(header.buffer), name)
    offset += 30 + name.length + entry.body.length
  }

  const centralSize = central.reduce((sum, part) => sum + part.length, 0)
  const eocd = new DataView(new ArrayBuffer(22))
  eocd.setUint32(0, 0x06054b50, true)
  eocd.setUint16(8, entries.length, true)
  eocd.setUint16(10, entries.length, true)
  eocd.setUint32(12, centralSize, true)
  eocd.setUint32(16, offset, true)

  const total = offset + centralSize + 22
  const out = new Uint8Array(total)
  let cursor = 0
  for (const part of [...parts, ...central, new Uint8Array(eocd.buffer)]) {
    out.set(part, cursor)
    cursor += part.length
  }
  return out
}

async function unzip(bytes: Uint8Array): Promise<Map<string, Uint8Array>> {
  const eocd = findEocd(bytes)
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength)
  const count = view.getUint16(eocd + 10, true)
  let cursor = view.getUint32(eocd + 16, true)
  const files = new Map<string, Uint8Array>()

  for (let i = 0; i < count; i++) {
    if (view.getUint32(cursor, true) !== 0x02014b50) throw new Error('Choose an IceTray backup zip.')
    const method = view.getUint16(cursor + 10, true)
    const compressed = view.getUint32(cursor + 20, true)
    const nameLen = view.getUint16(cursor + 28, true)
    const extraLen = view.getUint16(cursor + 30, true)
    const commentLen = view.getUint16(cursor + 32, true)
    const localOffset = view.getUint32(cursor + 42, true)
    const name = new TextDecoder().decode(bytes.subarray(cursor + 46, cursor + 46 + nameLen))
    cursor += 46 + nameLen + extraLen + commentLen

    const localNameLen = view.getUint16(localOffset + 26, true)
    const localExtraLen = view.getUint16(localOffset + 28, true)
    const start = localOffset + 30 + localNameLen + localExtraLen
    const payload = bytes.subarray(start, start + compressed)
    files.set(name, method === 0 ? payload : await inflateRaw(payload))
  }
  return files
}

function toArrayBuffer(bytes: Uint8Array): ArrayBuffer {
  return bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer
}

function findEocd(bytes: Uint8Array): number {
  const start = Math.max(0, bytes.length - 22 - 0xffff)
  for (let i = bytes.length - 22; i >= start; i--) {
    if (bytes[i] === 0x50 && bytes[i + 1] === 0x4b && bytes[i + 2] === 0x05 && bytes[i + 3] === 0x06) {
      return i
    }
  }
  throw new Error('Choose an IceTray backup zip.')
}

async function inflateRaw(data: Uint8Array): Promise<Uint8Array> {
  const stream = new Blob([toArrayBuffer(data)]).stream().pipeThrough(new DecompressionStream('deflate-raw'))
  return new Uint8Array(await new Response(stream).arrayBuffer())
}

const crcTable = new Uint32Array(256)
for (let n = 0; n < 256; n++) {
  let c = n
  for (let k = 0; k < 8; k++) c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1)
  crcTable[n] = c >>> 0
}

function crc32(data: Uint8Array): number {
  let c = 0xffffffff
  for (const byte of data) c = crcTable[(c ^ byte) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}
