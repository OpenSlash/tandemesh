// Run from web/ with node e2e/direct-activity.mjs after pnpm build.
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
  const tool = { id: 't', revision: 1, source: 'native', kind: 'tool', title: 'Read', status: 'started' }
  const messages = [{ id: 'm1', kind: 'activity', role: 'assistant', text: JSON.stringify(tool) }]
  await page.routeWebSocket('**/api/v1/live/hosts/h/ws*', ws => {
    const send = payload => ws.send(JSON.stringify({ type: 'activity', payload }))
    send({ ...tool, revision: 2, status: 'returned' })
    send(tool)
    send({ id: 'p', revision: 1, source: 'acp', kind: 'plan', steps: [{ text: 'Verify files', status: 'pending' }] })
    send({ id: 'c', revision: 1, source: 'codex', kind: 'test', title: 'go test', status: 'failed', exitCode: 1 })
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
  for (const label of ['Result received · outcome unknown', 'Verify files', 'Exit code 1']) {
    await page.getByText(label, { exact: true }).waitFor()
  }
  assert.equal(await page.getByText('Read', { exact: true }).count(), 1)
  assert.equal(await page.getByText('Started', { exact: true }).count(), 0)
  console.log('Direct activity passed')
} finally {
  await browser?.close()
  await server.close()
}
