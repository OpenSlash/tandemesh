// Run from web/ with node e2e/direct-queue.mjs after pnpm build.
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'
import { preview } from 'vite'

const server = await preview({ preview: { host: '127.0.0.1', port: 0 } })
const origin = `http://127.0.0.1:${server.httpServer.address().port}`
let browser
try {
  browser = await chromium.launch({ executablePath: process.env.EDGE_PATH })
  const page = await browser.newPage({ locale: 'en-US' })
  page.setDefaultTimeout(8000)
  page.on('pageerror', console.error)
  const conversation = { id: 'c1', workspaceId: 'w', machineId: 'm', runtimeId: 'mock', title: 'Local edits', cwd: '/demo', status: 'active', hostId: 'h', updatedAt: new Date().toISOString() }
  const messages = []
  const sent = []
  let emit
  await page.routeWebSocket('**/api/v1/live/hosts/h/ws*', ws => {
    emit = (payload, type = 'direct-queue') => ws.send(JSON.stringify({ type, payload }))
    ws.onMessage(data => sent.push(JSON.parse(data)))
    emit({ items: [] })
    emit({ action: 'lease', controller: true }, 'control')
  })
  await page.route('**/*', route => {
    const url = new URL(route.request().url())
    if (url.origin !== origin) return route.abort()
    const send = json => route.fulfill({ json })
    if (url.pathname === '/auth/me') return send({ user: 'dev' })
    if (!url.pathname.startsWith('/api/')) return route.continue()
    switch (url.pathname) {
      case '/api/v1/notifications': return send({ notifications: [] })
      case '/api/v1/workspaces': return send({ items: [{ id: 'w', name: 'Demo', slug: 'demo' }] })
      case '/api/v1/machines': return send({ items: [{ id: 'm', name: 'dev', status: 'online', labels: [], agents: [], runtimes: {} }] })
      case '/api/v1/conversations': return send({ items: [conversation] })
      case '/api/v1/conversations/c1': return send({ conversation, messages })
      case '/api/v1/live/hosts': return send({ items: [{ id: 'h' }] })
      default: return send({ items: [] })
    }
  })
  await page.goto(`${origin}/conversations`)
  const input = page.locator('textarea:visible').first()
  await input.fill('follow up')
  await input.press('Enter')
  await page.getByText('Saving…').waitFor()
  assert.equal(await input.inputValue(), 'follow up')
  const request = sent.find(f => f.payload.operation === 'add')
  assert.equal(request.payload.text, 'follow up')
  const item = { id: request.payload.id, text: 'follow up', state: 'queued' }
  emit({ items: [item], ack: item.id })
  const cancel = page.getByRole('button', { name: 'Cancel', exact: true })
  await cancel.waitFor()
  assert.equal(await input.inputValue(), '')
  await cancel.click()
  emit({ items: [{ ...item, state: 'uncertain' }] })
  await page.getByText('Skip and continue').waitFor()
  emit({ action: 'lease', controller: false }, 'control')
  await page.getByText('Skip and continue').waitFor({ state: 'detached' })
  assert.equal(sent.filter(f => f.payload.operation === 'cancel').length, 1)
  assert.equal(sent.filter(f => f.type === 'input').length, 0)
  console.log('Direct queue passed')
} finally {
  await browser?.close()
  await server.close()
}
