import { clsx, type ClassValue } from 'clsx'
import { extendTailwindMerge } from 'tailwind-merge'

const twMerge = extendTailwindMerge({
  // Our text sizes do not set a line height, so one after `leading-5` leaves it alone.
  override: { conflictingClassGroups: { 'font-size': [] } },
  // Unless told, it takes `border-b-hairline` for a color and drops it before `border-line`.
  extend: {
    classGroups: {
      'border-w': ['border-hairline'],
      'border-w-t': ['border-t-hairline'],
      'border-w-b': ['border-b-hairline'],
    },
  },
})

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}
