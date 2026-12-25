import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import test from 'node:test'
import { failureOf, splitFailure } from '../src/lib/failure.ts'

const t = (key) => key

test('a known code says what went wrong and what to do', () => {
  assert.deepEqual(failureOf(t, 'E_MODEL_QUOTA'), { title: 'failure.quota', hint: 'failure.quotaHint', telling: false })
  assert.equal(failureOf(t, 'E_WORKSPACE').telling, true)
  assert.equal(failureOf(t, 'E_SOMETHING_NEW'), undefined)
  assert.equal(failureOf(t, undefined), undefined)
})

test('a transcript failure is split into its code and message', () => {
  assert.deepEqual(splitFailure('E_AGENT_RPC: rpc error -32603: x'), { code: 'E_AGENT_RPC', message: 'rpc error -32603: x' })
  assert.deepEqual(splitFailure('connection lost: x'), { message: 'connection lost: x' })
})

test('every failure has its texts in every language, on the web and on phones', () => {
  const source = readFileSync(new URL('../src/lib/failure.ts', import.meta.url), 'utf8')
  const kinds = new Set([...source.matchAll(/^  E_[A-Z_]+: '(\w+)'/gm)].map((match) => match[1]))
  assert.ok(kinds.size > 10)
  for (const dir of ['../src/locales/', '../../apps/mobile/src/locales/']) {
    const url = new URL(dir, import.meta.url)
    for (const file of readdirSync(url).filter((name) => /^(de|en|fr|ja|ko|zh|zh-Hant)\.ts$/.test(name))) {
      const text = readFileSync(new URL(file, url), 'utf8')
      for (const kind of kinds) for (const key of [`'failure.${kind}'`, `'failure.${kind}Hint'`]) assert.ok(text.includes(key), `${dir}${file} ${key}`)
    }
  }
})
