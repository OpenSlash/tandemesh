// Run from web/ with node e2e/direct-continuity.mjs after pnpm build.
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
  const terminal = { id: 't1', shell: 'sh', status: 'running', workspaceId: 'w', machineId: 'm', createdAt: conversation.updatedAt }
  const work = [{ ...conversation, folder: '/demo', kind: 'conversation', online: true, state: 'waiting', source: 'acp' },
    { ...terminal, title: 'Local shell', kind: 'terminal', online: true, state: 'unknown', source: 'plane', updatedAt: conversation.updatedAt }]
  const sent = []
  let emit
  await page.routeWebSocket('**/api/v1/live/hosts/h/ws*', ws => {
    emit = (type, payload) => ws.send(JSON.stringify({ type, payload }))
    ws.onMessage(data => sent.push(JSON.parse(data)))
    emit('direct-queue', {items:[]})
    emit('control', {action:'lease', controller:false})
    for (const id of ['first','first','second']) emit('permission-request', {request_id:id, summary:id})
  })
  await page.routeWebSocket('**/terminal-sessions/t1/ws*', ws => {
    assert.equal(new URL(ws.url()).searchParams.get('mode'), 'watch')
    ws.onMessage(data => sent.push(data))
    for (const frame of [{ type: 'control' }, { type: 'terminal', terminal }, { type: 'output', seq: 2, data: 'abc ABC abc' }]) ws.send(JSON.stringify(frame))
  })
  await page.routeWebSocket('**/terminal-sessions/t2/ws*', ws => {
    assert.equal(new URL(ws.url()).searchParams.get('mode'), 'watch')
    ws.onMessage(data => sent.push(data))
    ws.send(JSON.stringify({type:'terminal',terminal:{...terminal,id:'t2'}}))
  })
  await page.route('**/*', route => {
    const url = new URL(route.request().url())
    if (url.origin !== origin) return route.abort()
    const send = json => route.fulfill({ json })
    if (url.pathname === '/auth/me') return send({ user: 'dev' })
    if (!url.pathname.startsWith('/api/')) return route.continue()
    switch (url.pathname) {
      case '/api/v1/attention': return send({items: [], work})
      case '/api/v1/terminal-sessions': return send({ items: [terminal,{...terminal,id:'t2'}] })
      case '/api/v1/notifications': return send({ notifications: [] })
      case '/api/v1/workspaces': return send({ items: [{ id: 'w', name: 'Demo', slug: 'demo' }] })
      case '/api/v1/machines': return send({ items: [{ id: 'm', name: 'dev', status: 'online', labels: [], agents: [], runtimes: {} }] })
      case '/api/v1/conversations': return send({ items: [conversation] })
      case '/api/v1/conversations/c1': return send({ conversation, messages: [] })
      case '/api/v1/live/hosts': return send({ items: [{ id: 'h' }] })
      default: return send({ items: [] })
    }
  })
  await page.goto(`${origin}/runs?scope=all&filter=attention`)
  await page.getByText('Work overview', { exact: false }).waitFor()
  await page.getByText('Local shell').click()
  await page.getByText('Some earlier output is missing').waitFor()
  await page.getByRole('button', { name: 'Search output' }).click()
  const input = page.getByPlaceholder('Search output')
  await input.fill('abc')
  await input.press('Enter')
  await page.getByText('1/3', {exact:true}).waitFor()
  await page.getByRole('button', {name:'Match case'}).click()
  await input.press('Enter')
  await page.getByText('1/2', {exact:true}).waitFor()
  await page.getByText('Latest', {exact:true}).click()
  await page.getByRole('combobox', {name:'Terminal', exact:true}).selectOption('t2')
  await page.reload()
  await page.getByRole('button',{name:'Search output'}).nth(1).waitFor()
  await page.getByRole('button',{name:'Leave view'}).click()
  await page.getByText('Select a conversation.', {exact:true}).waitFor()
  assert.deepEqual(sent, [])
  await page.goto(`${origin}/runs?scope=all&filter=attention`)
  await page.getByText('Local edits', {exact:true}).click()
  await page.getByRole('button', {name:'Take control',exact:true}).click()
  await expectFrame('take')
  emit('control', {action:'lease', controller:true})
  const approve = page.getByRole('button', {name:'Approve',exact:true})
  await approve.waitFor()
  emit('permission-cleared', {request_id:'first'})
  await page.locator('div').filter({has:approve}).filter({hasText:'second'}).last().waitFor()
  await approve.click()
  await expectFrame('second')
  emit('permission-cleared', {request_id:'second'})
  await approve.waitFor({state:'detached'})
  async function expectFrame(expected) {
    for (let i=0; i<50 && !sent.length; i++) await page.waitForTimeout(20)
    const frame = sent.shift()
    assert.equal(frame.payload.action ?? frame.payload.request_id,expected)
  }
  console.log('Overview, watch, gap, search, handoff and permission clears passed')
} finally {
  await browser?.close()
  await server.close()
}
