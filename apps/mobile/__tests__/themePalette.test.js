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
  const { actionHover, side, ...web } = webColors(opening) // The phone has no hover and no sidebar.
  const { fgSoft, ...mobile } = colors // The web writes this one inline, as fg/80.
  expect(actionHover && side && fgSoft).toBeTruthy()
  expect(mobile).toEqual(web)
})

const luminance = (hex) => {
  const [r, g, b] = [1, 3, 5].map((at) => {
    const value = parseInt(hex.slice(at, at + 2), 16) / 255
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
const contrast = (a, b) => {
  const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y)
  return (high + 0.05) / (low + 0.05)
}

test.each([
  ['dark', dark, '@theme {'],
  ['light', light, 'html[data-theme="light"] {'],
])('%s text is readable on every surface', (_, colors, opening) => {
  const surfaces = [webColors(opening).side, colors.bg, colors.panel, colors.panel2]
  const unreadable = ['fg', 'muted', 'faint', 'accent', 'ok', 'warn', 'err', 'info']
    .flatMap((name) => surfaces.map((surface) => [name, surface, contrast(colors[name], surface)]))
    .filter(([, , ratio]) => ratio < 4.5)
  expect(unreadable).toEqual([])
  expect(contrast(colors.actionFg, colors.action)).toBeGreaterThan(7)
  // The main button stands out from the page, and the current entry from the sidebar.
  expect(contrast(colors.action, colors.bg)).toBeGreaterThan(7)
  expect(contrast(colors.panel2, surfaces[0])).toBeGreaterThan(1.1)
})
