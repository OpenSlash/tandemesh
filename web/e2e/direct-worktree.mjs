// After pnpm build, run with node e2e/direct-worktree.mjs (local preview only).
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'
import { preview } from 'vite'

const server = await preview({ preview: { host: '127.0.0.1', port: 0 } })
const origin = `http://127.0.0.1:${server.httpServer.address().port}`
let browser
try {
  browser = await chromium.launch({ executablePath: process.env.EDGE_PATH })
  const page = await browser.newPage({ locale: 'en-US' })
  page.setDefaultTimeout(7000)
  const posts = []
  await page.route('**/*', route => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.origin !== origin) return route.abort()
    const send = json => route.fulfill({ json })
    if (url.pathname === '/auth/me') return send({ user: 'dev' })
    if (!url.pathname.startsWith('/api/')) return route.continue()
    if (req.method() === 'POST' && url.pathname.startsWith('/api/v1/conversations')) {
      posts.push({ path: url.pathname, body: req.postDataJSON() })
      return route.fulfill({ status: 409, json: { error: { message: 'Upgrade agentd' } } })
    }
    switch (url.pathname) {
      case '/api/v1/notifications': return send({ notifications: [] })
      case '/api/v1/workspaces': return send({ items: [{ id: 'w', name: 'Demo', slug: 'demo' }] })
      case '/api/v1/machines': return send({ items: [{ id: 'm', name: 'dev', status: 'online', labels: [], agents: [], runtimes: {}, runtimeDetails: [{ id: 'mock', name: 'Mock', status: 'ready' }] }] })
      case '/api/v1/fs/dirs': return send({ path: '/src', entries: [] })
      default: return send({ items: [] })
    }
  })
  await page.goto(`${origin}/conversations`)
  const start = page.getByRole('button', { name: 'Start', exact: true })
  await start.first().click()
  const checkbox = page.getByRole('checkbox', { name: /New Git worktree/ })
  assert.equal(await checkbox.isChecked(), false)
  await checkbox.check()
  await start.last().click()
  assert.equal(posts.length, 0)
  await page.getByRole('button', { name: 'Use this folder' }).click()
  await start.last().click()
  await page.getByText('Upgrade agentd').waitFor()
  assert.equal(posts.length, 1)
  assert.equal(posts[0].path, '/api/v1/conversations/worktree')
  assert.equal(posts[0].body.cwd, '/src')
  assert.equal(posts[0].body.machineId, 'm')
  console.log('Direct worktree passed')
} finally {
  await browser?.close()
  await server.close()
}
