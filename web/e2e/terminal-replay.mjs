// Run from web/ with node e2e/terminal-replay.mjs. No service or CLI is required.
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { chromium } from 'playwright-core'

const require = createRequire(import.meta.url)
const browser = await chromium.launch({ executablePath: process.env.EDGE_PATH })
try {
  const page = await browser.newPage()
  await page.addScriptTag({ path: require.resolve('@xterm/xterm') })
  const result = await page.evaluate(async () => {
    const open = () => {
      const t = new Terminal({ cols: 80, rows: 24, scrollback: 2000 })
      t.open(document.body.appendChild(document.createElement('div')))
      return t
    }
    const write = (t, data) => new Promise(resolve => t.write(data, resolve))
    const state = t => {
      const b = t.buffer.active
      return { type: b.type, x: b.cursorX, y: b.cursorY,
        rows: Array.from({ length: t.rows }, (_, i) => b.getLine(i + b.baseY)?.translateToString(true)) }
    }
    const prefix = 'shell\r\n\x1b[?1049h\x1b[2J\x1b[2;4H工作台 🧪\x1b[4;5Hbefore'
    const update = '\x1b[4;5H\x1b[Kafter\x1b[8;3Hready'
    const stream = new TextEncoder().encode(prefix + update)
    const reference = open(), resumed = open(), truncated = open()
    await write(reference, stream)
    // Split the stream within UTF-8 sequences and control sequences. Only a
    // viewer with the prefix can reconstruct the alternate buffer and cursor.
    for (let i = 0; i < stream.length; i += 3) await write(resumed, stream.slice(i, i + 3))
    await write(truncated, update)
    const full = state(reference), incremental = state(resumed), suffix = state(truncated)
    for (const t of [reference, resumed]) await write(t, '\x1b[?1049l')
    const normal = state(reference), returned = state(resumed)
    const samples = []
    for (const bytes of [4096, 1048576]) {
      const payload = 'a'.repeat(62).concat('\r\n').repeat(bytes / 64)
      const times = []
      for (let i = 0; i < 6; i++) {
        const start = performance.now()
        await write(resumed, payload)
        if (i > 0) times.push(performance.now() - start)
      }
      samples.push({ bytes, medianParseMs: times.sort((a, b) => a - b)[2] })
    }
    for (const t of [reference, resumed, truncated]) t.dispose()
    return { full, incremental, suffix, normal, returned, samples }
  })
  assert.equal(result.full.type, 'alternate')
  assert.match(result.full.rows[1], /工作台 🧪/)
  assert.match(result.full.rows[3], /after/)
  assert.deepEqual(result.incremental, result.full)
  assert.notDeepEqual(result.suffix, result.full)
  assert.equal(result.normal.type, 'normal')
  assert.match(result.normal.rows[0], /shell/)
  assert.deepEqual(result.returned, result.normal)
  console.log('Incremental alternate-screen, cursor and normal-buffer restoration passed; suffix alone is incomplete.')
  console.table(result.samples)
} finally {
  await browser.close()
}
