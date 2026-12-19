// Run from web/ with node e2e/direct-changes.mjs after pnpm build.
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
  const conversation = { id: 'c1', workspaceId: 'w', machineId: 'm', runtimeId: 'mock', title: 'Local edits', cwd: '/demo', status: 'disconnected', updatedAt: new Date().toISOString() }
  const file = 'src/a +#?.ts'
  const reads = []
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
      case '/api/v1/conversations/c1': return send({ conversation, messages: [] })
      case '/api/v1/conversations/c1/changes': {
        const selected = url.searchParams.get('file')
        reads.push(selected)
        return send({ cwd: '/demo', repository: true, branch: 'feature', head: '123456789',
          files: [{ path: file, status: 'MM' }, { path: 'new.txt', status: '??' }],
          patch: selected === file ? { path: file, staged: '+first', unstaged: '-second', truncated: true } : undefined })
      }
      default: return send({ items: [] })
    }
  })
  await page.goto(`${origin}/conversations`)
  const open = page.getByRole('button', { name: 'Changes', exact: true })
  await open.waitFor()
  assert.deepEqual(reads, [])
  await open.click()
  const dialog = page.getByRole('dialog')
  await dialog.getByText(/feature · 12345678/).waitFor()
  assert.ok(await dialog.getByRole('button', { name: /new.txt/ }).isDisabled())
  await dialog.getByText(file, { exact: true }).click()
  for (const text of ['+first', '-second', 'Partial preview']) await dialog.getByText(text).waitFor()
  await page.keyboard.press('Escape')
  await open.click()
  await dialog.getByText(/Select a tracked file/).waitFor()
  assert.deepEqual(reads, [null, file, null])
  console.log('Direct changes passed')
} finally {
  await browser?.close()
  await server.close()
}
