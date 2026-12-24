import { readFileSync } from 'fs'
import { join } from 'path'
import { dark, light } from '../src/lib/theme'

const css = readFileSync(join(__dirname, '../../../web/src/index.css'), 'utf8')

// The colors in the first block that starts with `opening`, by their name here.
function webColors(opening) {
  const start = css.indexOf(opening)
  const block = css.slice(start, css.indexOf('}', start))
  return Object.fromEntries(
    [...block.matchAll(/--color-([\w-]+): (#[0-9a-f]{6});/g)].map(([, name, value]) => [
      name === 'dim' ? 'faint' : name.replace(/-(\w)/g, (_, letter) => letter.toUpperCase()),
      value,
    ]),
  )
}

test.each([
  ['dark', dark, '@theme {'],
  ['light', light, 'html[data-theme="light"] {'],
])('the %s palette matches the web', (_, colors, opening) => {
  const { actionHover, ...web } = webColors(opening) // The phone has no hover.
  const { fgSoft, ...mobile } = colors // The web writes this one inline, as fg/80.
  expect(actionHover && fgSoft).toBeTruthy()
  expect(mobile).toEqual(web)
})
