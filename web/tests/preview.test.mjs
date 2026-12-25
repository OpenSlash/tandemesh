import assert from 'node:assert/strict'
import test from 'node:test'
import { parsePreviewTarget, previewHost } from '../src/lib/preview.ts'

test('a port is read on its own or within a local address', () => {
  for (const [text, port, path] of [['3000', 3000, '/'], [':8080/a', 8080, '/a'], ['localhost:5173/docs?x=1', 5173, '/docs?x=1'], ['http://127.0.0.1:80/', 80, '/'], ['http://[::1]:4000', 4000, '/']]) {
    assert.deepEqual(parsePreviewTarget(text), { port, path }, text)
  }
  for (const text of ['', '0', '70000', 'example.com:3000', 'http://example.com', 'localhost']) assert.equal(parsePreviewTarget(text), undefined, text)
})

test('a preview is reached on the host that serves the plane', () => {
  assert.deepEqual(previewHost({ protocol: 'http:', hostname: '127.0.0.1' }, { mode: 'local' }), { protocol: 'http:', hostname: '127.0.0.1', foreign: false })
  assert.deepEqual(previewHost({ protocol: 'https:', hostname: 'plane.tail1.ts.net' }), { protocol: 'https:', hostname: 'plane.tail1.ts.net', foreign: false })
  assert.equal(previewHost({ protocol: 'https:', hostname: 'plane.example.com' }), undefined)
})

test("a desktop on a remote plane opens previews at that plane's host", () => {
  const page = { protocol: 'http:', hostname: '127.0.0.1' }
  assert.deepEqual(previewHost(page, { mode: 'remote', url: 'http://10.0.0.5:8080' }), { protocol: 'http:', hostname: '10.0.0.5', foreign: true })
  assert.equal(previewHost(page, { mode: 'remote', url: 'https://plane.example.com' }), undefined)
  assert.equal(previewHost(page, { mode: 'remote', url: 'http://100.64.0.2', remoteTailscale: { enabled: true } }), undefined)
})
