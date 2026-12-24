import type { Config } from 'tailwindcss'
import plugin from 'tailwindcss/plugin'
import { platformSelect } from 'nativewind/theme'
import { font } from './src/lib/font'
import { dark, light, type ThemeColors } from './src/lib/palette'

// The web's class names for the palette: `action-fg`, and `dim` for what is `faint` here.
const token = (name: string) => (name === 'faint' ? 'dim' : name.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`))
const names = Object.keys(light) as (keyof ThemeColors)[]
const channels = (hex: string) => [1, 3, 5].map((at) => parseInt(hex.slice(at, at + 2), 16)).join(' ')
const variables = (colors: ThemeColors) => Object.fromEntries(names.map((name) => [`--${token(name)}`, channels(colors[name])]))

export default {
  darkMode: 'class',
  content: ['./App.tsx', './src/**/*.{ts,tsx}'],
  // Tailwind drops the dark palette below unless something names the class.
  safelist: ['dark'],
  presets: [require('nativewind/preset')],
  theme: {
    fontSize: Object.fromEntries(Object.entries(font).map(([name, size]) => [name, `${size}px`])),
    extend: {
      fontFamily: { mono: platformSelect({ ios: 'Menlo', default: 'monospace' }) },
      colors: Object.fromEntries(names.map((name) => [token(name), `rgb(var(--${token(name)}) / <alpha-value>)`])),
    },
  },
  plugins: [plugin(({ addBase }) => addBase({ ':root': variables(light), '.dark:root': variables(dark) }))],
} satisfies Config
