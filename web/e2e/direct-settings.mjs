// Run from web/ with node e2e/direct-settings.mjs after pnpm build.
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
  const mode = { kind: 'select', id: 'style', name: 'Work mode', current: 'ask', options: [{ id: 'ask', title: 'Ask' }, { id: 'plan', title: 'Plan only' }] }
  let emit
  const selection = Promise.withResolvers()
  await page.routeWebSocket('**/api/v1/live/hosts/h/ws*', ws => {
    emit = (payload, type = 'keepalive') => ws.send(JSON.stringify({ type, payload }))
    ws.onMessage(data => {
      const frame = JSON.parse(data)
      if (frame.type === 'session-config') selection.resolve(frame)
    })
    emit({ acp_settings: [mode] })
    emit({ cwd: '/demo' })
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
  const button = page.getByRole('combobox', { name: 'Work mode' })
  await button.click()
  await page.getByRole('option', { name: 'Plan only' }).click()
  const frame = await Promise.race([selection.promise, page.waitForTimeout(5000).then(() => null)])
  assert.deepEqual(frame, { type: 'session-config', payload: { acp_setting: { kind: 'select', id: 'style', value: 'plan' } } })
  assert.match(await button.innerText(), /Ask/)
  emit({}, 'acp-setting-error')
  await page.getByText(/did not confirm/).waitFor()
  emit({ acp_settings: [{ ...mode, current: 'plan' }] })
  await button.getByText('Plan only').waitFor()
  emit({ action: 'lease', controller: false }, 'control')
  await page.locator('[aria-label="Work mode"]:disabled').waitFor()
  emit({ acp_settings: [] })
  await button.waitFor({ state: 'detached' })
  console.log('Direct ACP settings passed')
} finally {
  await browser?.close()
  await server.close()
}
