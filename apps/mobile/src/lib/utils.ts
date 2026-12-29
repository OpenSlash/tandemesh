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

// Ids the plane makes up itself, such as auto_… or ws_…: they tell a reader nothing.
const MADE_UP = /^[a-z]+_[0-9A-HJKMNP-TV-Z]{26}(@|$)|^ws_/

/** A work id as a reader can use it: the plane's own ids are left out, a local task's kept short (the web's readableWorkId). */
export function readableWorkId(id = '') {
  // A ULID starts with its time, so tasks made together differ at the end.
  if (/^(tsk|task)_/.test(id)) return id.slice(-6)
  return MADE_UP.test(id) ? '' : id
}

/** A work id short enough for a line: a UUID by its first part. */
export function shortWorkId(id = '') {
  const readable = readableWorkId(id)
  return /^[0-9a-f]{8}-[0-9a-f]{4}-/i.test(readable) ? readable.slice(0, 8) : readable
}
