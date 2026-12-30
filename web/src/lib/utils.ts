import type { KeyboardEvent } from 'react'
import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

/**
 * Whether a key press belongs to an input method, such as the Enter that
 * picks a Chinese word. WebKit, which the desktop app uses, ends the
 * composition before that Enter arrives; only its keyCode 229 tells.
 */
export function isComposing(event: KeyboardEvent) {
  return event.nativeEvent.isComposing || event.keyCode === 229
}

export function shortId(id: string, n = 8) {
  return id.length <= n ? id : id.slice(-n)
}

// refId strips the object prefix and keeps the first n characters of the ULID,
// which are time-ordered and stable, e.g. run_01JBQ4M8Z3 -> 01JBQ4M8.
export function refId(id: string, n = 8) {
  const value = id.replace(/^(run|mch|apr|agt|bnd)_/, '')
  return value.slice(0, n)
}

// compactId keeps the prefix but shortens the ULID, e.g. run_01JBQ4M8.
export function compactId(id: string, n = 8) {
  const match = id.match(/^(run|mch|apr|agt|bnd)_(.+)$/)
  return match ? `${match[1]}_${match[2].slice(0, n)}` : id.slice(0, n)
}

/**
 * A task's id on its platform, short enough to read: an issue's number or key
 * stays, a UUID or an id made here keeps the part that tells tasks apart.
 */
// Ids the plane makes up itself, such as auto_… or ws_…: they tell a reader nothing.
const MADE_UP = /^[a-z]+_[0-9A-HJKMNP-TV-Z]{26}(@|$)|^ws_/

/** A work id as a reader can use it: the plane's own ids are left out, a local task's kept short. */
export function readableWorkId(id = '') {
  // A ULID starts with its time, so tasks made together differ at the end.
  if (/^(tsk|task)_/.test(id)) return id.slice(-6)
  return MADE_UP.test(id) ? '' : id
}

export function shortWorkId(id: string) {
  const readable = readableWorkId(id)
  return /^[0-9a-f]{8}-[0-9a-f]{4}-/i.test(readable) ? readable.slice(0, 8) : readable
}

export function age(iso: string) {
  const then = new Date(iso).getTime()
  if (!then) return ''
  const s = Math.max(0, Math.floor((Date.now() - then) / 1000))
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}m`
  const h = Math.floor(m / 60)
  if (h < 24) return `${h}h`
  return `${Math.floor(h / 24)}d`
}

/** What was added to a message while it was being sent; nothing when only that is left. */
export function unsent(current: string, sent: string): string {
  const start = sent.trimEnd()
  return current.startsWith(start) ? current.slice(start.length).trimStart() : current
}

/** A size in bytes as people read it. */
export function formatSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(bytes < 10 * 1024 ? 1 : 0)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}
