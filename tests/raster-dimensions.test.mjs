import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readRasterDimensions } from '../app/utils/raster-dimensions.ts'

test('reads PNG dimensions before bitmap allocation', () => {
  const b = new Uint8Array(33)
  const v = new DataView(b.buffer)
  v.setUint32(0, 0x89504e47)
  v.setUint32(4, 0x0d0a1a0a)
  v.setUint32(8, 13)
  v.setUint32(12, 0x49484452)
  v.setUint32(16, 6700)
  v.setUint32(20, 4466)
  assert.deepEqual(readRasterDimensions(v, 'image/png'), { width: 6700, height: 4466 })
  assert.equal(readRasterDimensions(new DataView(b.buffer, 0, 20), 'image/png'), null)
})

test('reads JPEG dimensions before bitmap allocation and rejects truncated headers', () => {
  const b = new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 0, 4, 0, 0, 0xff, 0xc2, 0, 8, 8, 0x11, 0x72, 0x1a, 0x2c, 1])
  assert.deepEqual(readRasterDimensions(new DataView(b.buffer), 'image/jpeg'), { width: 6700, height: 4466 })
  assert.equal(readRasterDimensions(new DataView(b.buffer, 0, 14), 'image/jpeg'), null)
})
