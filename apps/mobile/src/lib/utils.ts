import { clsx, type ClassValue } from 'clsx'
import { extendTailwindMerge } from 'tailwind-merge'

// Unless told, it takes `border-b-hairline` for a color and drops it before `border-line`.
const twMerge = extendTailwindMerge({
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
