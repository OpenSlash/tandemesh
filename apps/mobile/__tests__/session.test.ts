import { withHost } from '../src/lib/session'

test('puts the active address first and drops duplicates', () => {
  const session = { host: 'http://a:8080', token: 't', hosts: ['http://a:8080', 'http://b:8080/', 'http://b:8080'] }
  expect(withHost(session, 'http://b:8080')).toEqual({
    host: 'http://b:8080',
    token: 't',
    hosts: ['http://b:8080', 'http://a:8080'],
  })
})

test('adds an address typed by hand', () => {
  const session = { host: 'http://a:8080', token: 't', hosts: ['http://a:8080'] }
  expect(withHost(session, ' http://c:8080/ ').hosts).toEqual(['http://c:8080', 'http://a:8080'])
})

test('upgrades a session saved before multi-address support', () => {
  expect(withHost({ host: 'http://a:8080', token: 't', hosts: [] }, 'http://a:8080').hosts).toEqual(['http://a:8080'])
})
