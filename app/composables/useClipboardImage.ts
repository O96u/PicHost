import type { Ref } from 'vue'
import type { CompressionReport } from '~/types/image'
import { readRasterDimensions } from '~/utils/raster-dimensions'

export type ClientCompressionMode = 'lossy' | 'lossless'

export interface CompressOptions {
  enabled: boolean
  maxWidth?: number
  quality?: number
  mode?: ClientCompressionMode
  skipReason?: CompressionReport['reason']
}

export interface PreparedUpload {
  file: File
  report?: CompressionReport
}

function unchanged(file: File, reason: CompressionReport['reason'], width?: number, height?: number): PreparedUpload {
  return { file, report: { reason, beforeBytes: file.size, afterBytes: file.size, beforeWidth: width, beforeHeight: height, afterWidth: width, afterHeight: height } }
}

// APNG must never be flattened by the canvas encoder. Inspect actual PNG chunks.
function isAnimatedPNG(data: DataView): boolean {
  if (data.byteLength < 8 || data.getUint32(0) !== 0x89504e47 || data.getUint32(4) !== 0x0d0a1a0a) throw new Error('Invalid PNG')
  for (let offset = 8; offset + 12 <= data.byteLength;) {
    const length = data.getUint32(offset)
    if (length > data.byteLength - offset - 12) throw new Error('Invalid PNG chunk')
    const kind = data.getUint32(offset + 4)
    if (kind === 0x6163544c) return true
    if (kind === 0x49454e44) return false
    offset += length + 12
  }
  throw new Error('Invalid PNG')
}

async function isLosslessWebP(blob: Blob): Promise<boolean> {
  const data = new DataView(await blob.arrayBuffer())
  if (data.byteLength < 20 || data.getUint32(0) !== 0x52494646 || data.getUint32(8) !== 0x57454250 || data.getUint32(4, true) + 8 !== data.byteLength) return false
  let lossless = false
  for (let offset = 12; offset + 8 <= data.byteLength;) {
    const kind = data.getUint32(offset)
    const length = data.getUint32(offset + 4, true)
    if (length > data.byteLength - offset - 8) return false
    if (kind === 0x56503820 || kind === 0x414e494d || kind === 0x414e4d46) return false
    if (kind === 0x5650384c) lossless = true
    offset += 8 + length + (length % 2)
  }
  return lossless
}

async function sameDecodedPixels(blob: Blob, canvas: HTMLCanvasElement, original: CanvasRenderingContext2D): Promise<boolean> {
  const bitmap = await createImageBitmap(blob)
  const decoded = document.createElement('canvas')
  try {
    if (bitmap.width !== canvas.width || bitmap.height !== canvas.height) return false
    decoded.width = bitmap.width
    decoded.height = bitmap.height
    const ctx = decoded.getContext('2d', { willReadFrequently: true })
    if (!ctx) return false
    ctx.drawImage(bitmap, 0, 0)
    // Compare in strips to avoid allocating two full-resolution RGBA buffers.
    for (let y = 0; y < canvas.height; y += 64) {
      const height = Math.min(64, canvas.height - y)
      const before = original.getImageData(0, y, canvas.width, height).data
      const after = ctx.getImageData(0, y, canvas.width, height).data
      for (let i = 0; i < before.length; i++) {
        if (before[i] !== after[i]) return false
      }
    }
    return true
  } finally {
    bitmap.close()
    decoded.width = decoded.height = 0
  }
}

export async function prepareFileForUpload(file: File, options: CompressOptions): Promise<PreparedUpload> {
  if (!options.enabled) return { file }
  if (options.skipReason) return unchanged(file, options.skipReason)
  if (file.type !== 'image/jpeg' && file.type !== 'image/png') return unchanged(file, 'unsupported')
  // Bound client memory use. The server remains authoritative for size and format limits.
  if (file.size > 32 * 1024 * 1024) return unchanged(file, 'limit')
  let bitmap: ImageBitmap | undefined
  let canvas: HTMLCanvasElement | undefined
  try {
    const data = new DataView(await file.arrayBuffer())
    const dimensions = readRasterDimensions(data, file.type)
    if (!dimensions || !dimensions.width || !dimensions.height) return unchanged(file, 'encoder')
    const originalPixels = dimensions.width * dimensions.height
    const maxWidth = options.maxWidth ?? 0
    const lossless = options.mode === 'lossless'
    // Do not decode a large bitmap merely to discover that we cannot process it.
    if (originalPixels > 32_000_000 || (originalPixels > 16_000_000 && (lossless || maxWidth === 0))) {
      return unchanged(file, 'limit', dimensions.width, dimensions.height)
    }
    if (file.type === 'image/png' && isAnimatedPNG(data)) return unchanged(file, 'animated')
    bitmap = await createImageBitmap(file)
    const beforeWidth = bitmap.width
    const beforeHeight = bitmap.height
    const keep = (reason: CompressionReport['reason']) => unchanged(file, reason, beforeWidth, beforeHeight)
    if (!beforeWidth || !beforeHeight || beforeWidth * beforeHeight > 32_000_000) return keep('limit')
    const scale = !lossless && maxWidth > 0 ? Math.min(1, maxWidth / beforeWidth) : 1
    const width = Math.max(1, Math.round(beforeWidth * scale))
    const height = Math.max(1, Math.round(beforeHeight * scale))
    if (width * height > 16_000_000) return keep('limit')
    canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d', { willReadFrequently: lossless })
    if (!ctx) return keep('encoder')
    ctx.drawImage(bitmap, 0, 0, width, height)
    const blob = await new Promise<Blob | null>((resolve) => {
      canvas!.toBlob(resolve, 'image/webp', lossless ? 1 : options.quality ?? 0.8)
    })
    if (!blob || blob.type !== 'image/webp') return keep('encoder')
    if (blob.size >= file.size) return keep('not-smaller')
    if (lossless && (!await isLosslessWebP(blob) || !await sameDecodedPixels(blob, canvas, ctx))) return keep('lossless-unavailable')
    const baseName = file.name.replace(/\.[^.]+$/, '') || 'image'
    return {
      file: new File([blob], baseName + '.webp', { type: 'image/webp' }),
      report: { reason: lossless ? 'lossless' : 'compressed', beforeBytes: file.size, afterBytes: blob.size, beforeWidth, beforeHeight, afterWidth: width, afterHeight: height }
    }
  } catch {
    return unchanged(file, 'encoder')
  } finally {
    bitmap?.close()
    if (canvas) canvas.width = canvas.height = 0
  }
}

export async function prepareFilesForUpload(files: File[], options: CompressOptions): Promise<File[]> {
  const prepared: File[] = []
  for (const file of files) prepared.push((await prepareFileForUpload(file, options)).file)
  return prepared
}

export function useClipboardImage(_target?: Ref<HTMLElement | null>) {
  function onPaste(event: ClipboardEvent, onFiles: (files: File[]) => void) {
    const items = event.clipboardData?.items
    if (!items?.length) return

    const files: File[] = []
    for (const item of items) {
      if (item.kind === 'file' && item.type.startsWith('image/')) {
        const file = item.getAsFile()
        if (file) files.push(file)
      }
    }

    if (files.length) {
      event.preventDefault()
      onFiles(files)
    }
  }

  function bindPaste(onFiles: (files: File[]) => void) {
    const handler = (event: ClipboardEvent) => onPaste(event, onFiles)

    onMounted(() => {
      window.addEventListener('paste', handler)
    })

    onUnmounted(() => {
      window.removeEventListener('paste', handler)
    })
  }

  return { bindPaste, onPaste }
}
