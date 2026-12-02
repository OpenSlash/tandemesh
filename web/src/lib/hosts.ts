import { isDesktopRuntime } from '../components/app-topbar'
import type { Machine } from './api'

let localHostName: string | undefined

/** Set once the desktop shell reports this computer's host name. */
export function setLocalHostName(name: string | undefined) {
  localHostName = name || undefined
}

/**
 * Reports whether a host is the computer running this desktop app. The
 * desktop starts its own daemon with the "desktop" label; several desktops
 * can share a plane, so the name must match too. In a plain browser no host
 * is local.
 */
export function isLocalHost(machine: Pick<Machine, 'labels' | 'name'>): boolean {
  if (!isDesktopRuntime() || !(machine.labels ?? []).includes('desktop')) return false
  // A shell too old to report its name can only go by the label.
  return localHostName === undefined || machine.name === localHostName
}
