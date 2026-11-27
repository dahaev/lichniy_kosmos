import type { components } from '@/api/schema'

type Schemas = components['schemas']

/**
 * Synthetic files of the stand for `GET /api/v1/orders/{id}/files/{kind}`
 * (SCR-07 Р-E9). The PNG is drawn here — a night gradient, a pale disc and a
 * ring, no likeness of a real illustration — in the 2:3 proportion of the
 * real one at a tenth of its size; the PDF is one page that says it is a
 * test file. Nothing comes from the network or the scene plates.
 */

export const ILLUSTRATION_SIZE = { width: 128, height: 192 } as const

const CRC_TABLE = (() => {
  const table = new Uint32Array(256)
  for (let n = 0; n < 256; n++) {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    table[n] = c >>> 0
  }
  return table
})()

function crc32(bytes: Uint8Array): number {
  let c = 0xffffffff
  for (const byte of bytes) c = (CRC_TABLE[(c ^ byte) & 0xff] as number) ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

function adler32(bytes: Uint8Array): number {
  let a = 1
  let b = 0
  for (const byte of bytes) {
    a = (a + byte) % 65521
    b = (b + a) % 65521
  }
  return ((b << 16) | a) >>> 0
}

function u32(value: number): number[] {
  return [(value >>> 24) & 0xff, (value >>> 16) & 0xff, (value >>> 8) & 0xff, value & 0xff]
}

/** zlib stream of stored (uncompressed) deflate blocks: valid, simple, a few dozen kilobytes here. */
function zlibStored(data: Uint8Array): Uint8Array {
  const out: number[] = [0x78, 0x01]
  for (let at = 0; at < data.length || at === 0; at += 65535) {
    const block = data.subarray(at, Math.min(at + 65535, data.length))
    const last = at + 65535 >= data.length ? 1 : 0
    out.push(last, block.length & 0xff, block.length >>> 8, ~block.length & 0xff, (~block.length >>> 8) & 0xff)
    for (const byte of block) out.push(byte)
    if (data.length === 0) break
  }
  out.push(...u32(adler32(data)))
  return Uint8Array.from(out)
}

function chunk(type: string, data: Uint8Array): number[] {
  const typed = new TextEncoder().encode(type)
  const body = new Uint8Array(typed.length + data.length)
  body.set(typed)
  body.set(data, typed.length)
  return [...u32(data.length), ...body, ...u32(crc32(body))]
}

function pixel(x: number, y: number, w: number, h: number): [number, number, number] {
  const t = y / h
  // Deep midnight to a warm haze at the foot.
  let r = 7 + 30 * t * t
  let g = 17 + 22 * t * t
  let b = 29 + 14 * t
  const cx = w * 0.5
  const cy = h * 0.4
  const d = Math.hypot(x - cx, y - cy)
  const disc = w * 0.22
  if (d < disc) {
    const lit = Math.max(0, 1 - Math.hypot(x - cx - disc * 0.35, y - cy + disc * 0.35) / (disc * 1.6))
    r = 60 + 170 * lit
    g = 58 + 140 * lit
    b = 66 + 90 * lit
  } else {
    const ring = Math.abs(d - w * 0.36)
    if (ring < 0.7) {
      r += 120
      g += 100
      b += 70
    }
    const glow = Math.max(0, 1 - (d - disc) / (w * 0.12))
    r += 40 * glow
    g += 32 * glow
    b += 20 * glow
  }
  // A few fixed stars: a hash of the position, not randomness.
  if (((x * 73856093) ^ (y * 19349663)) % 211 === 0) {
    r = 230
    g = 225
    b = 210
  }
  return [Math.min(255, Math.round(r)), Math.min(255, Math.round(g)), Math.min(255, Math.round(b))]
}

let png: Uint8Array | null = null

export function syntheticIllustration(): Uint8Array {
  if (png) return png
  const { width: w, height: h } = ILLUSTRATION_SIZE
  const raw = new Uint8Array(h * (1 + w * 3))
  for (let y = 0; y < h; y++) {
    const row = y * (1 + w * 3)
    raw[row] = 0
    for (let x = 0; x < w; x++) raw.set(pixel(x, y, w, h), row + 1 + x * 3)
  }
  const header = Uint8Array.from([...u32(w), ...u32(h), 8, 2, 0, 0, 0])
  png = Uint8Array.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, ...chunk('IHDR', header), ...chunk('IDAT', zlibStored(raw)), ...chunk('IEND', new Uint8Array())])
  return png
}

/** A one-page PDF with an ASCII line; offsets in the xref table are computed, so readers open it. */
export function syntheticPdf(): Uint8Array {
  const text = 'Synthetic test PDF. Not a reading.'
  const stream = `BT /F1 18 Tf 72 720 Td (${text}) Tj ET`
  const objects = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>',
    `<< /Length ${String(stream.length)} >>\nstream\n${stream}\nendstream`,
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
  ]
  let body = '%PDF-1.4\n'
  const offsets: number[] = []
  objects.forEach((object, i) => {
    offsets.push(body.length)
    body += `${String(i + 1)} 0 obj\n${object}\nendobj\n`
  })
  const xref = body.length
  body += `xref\n0 ${String(objects.length + 1)}\n0000000000 65535 f \n`
  for (const offset of offsets) body += `${String(offset).padStart(10, '0')} 00000 n \n`
  body += `trailer\n<< /Size ${String(objects.length + 1)} /Root 1 0 R >>\nstartxref\n${String(xref)}\n%%EOF\n`
  return new TextEncoder().encode(body)
}

/** TXT is assembled from the accepted text on every request (ARCH §14): summary, chapters, questions. */
export function readingText(reading: Schemas['Reading']): string {
  const chapters = reading.sections.map((section) => `${section.title}\n\n${section.text}`)
  const questions = reading.questions.map((q) => `— ${q}`).join('\n')
  return [reading.summary, ...chapters, `Вопросы для размышления\n\n${questions}`].join('\n\n\n') + '\n'
}

export const fileNames: Record<Schemas['OrderFileKind'], string> = {
  txt: 'razbor.txt',
  png: 'illyustraciya.png',
  pdf: 'razbor.pdf',
}

export const fileTypes: Record<Schemas['OrderFileKind'], string> = {
  txt: 'text/plain; charset=utf-8',
  png: 'image/png',
  pdf: 'application/pdf',
}
