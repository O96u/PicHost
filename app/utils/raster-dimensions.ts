// Inspect the encoded header before allocating a browser bitmap. The server still
// validates the entire image; these dimensions only guard optional client work.
export function readRasterDimensions(data: DataView, mime: string): { width: number, height: number } | null {
  if (mime === 'image/png') {
    if (data.byteLength < 33 || data.getUint32(0) !== 0x89504e47 || data.getUint32(4) !== 0x0d0a1a0a || data.getUint32(8) !== 13 || data.getUint32(12) !== 0x49484452) return null
    return { width: data.getUint32(16), height: data.getUint32(20) }
  }
  if (mime !== 'image/jpeg' || data.byteLength < 4 || data.getUint16(0) !== 0xffd8) return null
  for (let offset = 2; offset < data.byteLength;) {
    if (data.getUint8(offset++) !== 0xff) return null
    while (offset < data.byteLength && data.getUint8(offset) === 0xff) offset++
    if (offset >= data.byteLength) return null
    const marker = data.getUint8(offset++)
    if (marker === 0xda || marker === 0xd9 || marker === 0x00) return null
    if (marker === 1 || (marker >= 0xd0 && marker <= 0xd7)) continue
    if (offset + 2 > data.byteLength) return null
    const length = data.getUint16(offset)
    if (length < 2 || length > data.byteLength - offset) return null
    if ([0xc0, 0xc1, 0xc2, 0xc3, 0xc5, 0xc6, 0xc7, 0xc9, 0xca, 0xcb, 0xcd, 0xce, 0xcf].includes(marker)) {
      if (length < 8) return null
      return { width: data.getUint16(offset + 5), height: data.getUint16(offset + 3) }
    }
    offset += length
  }
  return null
}
