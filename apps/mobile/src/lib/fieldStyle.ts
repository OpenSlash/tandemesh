import type { ThemeColors } from './palette'

/** `field` of components/ui/input, for the screens that do not use class names yet. */
export const fieldStyle = (c: ThemeColors) => ({
  minHeight: 40,
  borderRadius: 6,
  borderWidth: 1,
  borderColor: c.line2,
  backgroundColor: c.panel,
  paddingHorizontal: 10,
})
