import { Platform } from 'react-native'
import { normalizeBaseUrl } from './api'

const SERVICE = 'com.tandemesh.mobile.session'
const USERNAME = 'tandemesh'
const STORAGE_KEY = 'tandemesh.mobile.session'
const isHarmony = (Platform.OS as string) === 'harmony'

export interface MobileSession {
  // The address that answered last; tried first on the next start.
  host: string
  token: string
  // Every address the plane offered at pairing (LAN, VPN, …), host included.
  hosts: string[]
}

export function withHost(session: MobileSession, host: string): MobileSession {
  const active = normalizeBaseUrl(host)
  const others = session.hosts.map(normalizeBaseUrl).filter((entry) => entry && entry !== active)
  return { ...session, host: active, hosts: [active, ...new Set(others)] }
}

interface HarmonySecureStore {
  set(key: string, value: string): Promise<string>
  get(key: string): Promise<string>
  remove(key: string): Promise<string>
}

function keychain(): typeof import('react-native-keychain') {
  // Loaded lazily so HarmonyOS never initializes the unsupported native module.
  return require('react-native-keychain') as typeof import('react-native-keychain')
}

function harmonySecure(): HarmonySecureStore {
  // HUKS-backed adapter: ciphertext is encrypted with a hardware-protected key.
  return require('@react-native-ohos/react-native-secure-key-store').default as HarmonySecureStore
}

function harmonyLegacy(): {
  getItem: (key: string) => Promise<string | null>
  setItem: (key: string, value: string) => Promise<void>
  removeItem: (key: string) => Promise<void>
} {
  // Old AsyncStorage token, kept only for migration.
  return require('@react-native-ohos/async-storage').default
}

async function loadHarmonySession(): Promise<string | null> {
  try {
    return await harmonySecure().get(STORAGE_KEY)
  } catch (error) {
    // The store rejects both when it has no entry and when it cannot read one.
    if (!String((error as Error)?.message ?? error).includes('key does not present')) throw error
  }
  const legacy = await harmonyLegacy().getItem(STORAGE_KEY)
  if (!legacy) return null
  try {
    await harmonySecure().set(STORAGE_KEY, legacy)
    await harmonyLegacy().removeItem(STORAGE_KEY)
  } catch {
    // The old entry stays and is moved on a later start.
  }
  return legacy
}

export async function saveSession(session: MobileSession): Promise<void> {
  const payload = JSON.stringify(session)
  if (isHarmony) {
    await harmonySecure().set(STORAGE_KEY, payload)
    await harmonyLegacy().removeItem(STORAGE_KEY).catch(() => undefined)
    return
  }
  await keychain().setGenericPassword(USERNAME, payload, { service: SERVICE })
}

/**
 * The saved pairing, or null when there is none. Rejects when the secure storage could not
 * be read: the phone may well be paired, so callers must not treat it as unpaired.
 */
export async function loadSession(): Promise<MobileSession | null> {
  let raw: string | null
  if (isHarmony) {
    raw = await loadHarmonySession()
  } else {
    const stored = await keychain().getGenericPassword({ service: SERVICE })
    raw = stored ? stored.password : null
  }
  if (!raw) return null
  let parsed: Partial<MobileSession>
  try {
    parsed = JSON.parse(raw) as Partial<MobileSession>
  } catch {
    return null // damaged for good; only pairing again helps
  }
  if (!parsed.host || !parsed.token) return null
  // Sessions saved before multi-address support carry only host.
  const hosts = Array.isArray(parsed.hosts) ? parsed.hosts.filter((entry) => typeof entry === 'string') : []
  return withHost({ host: parsed.host, token: parsed.token, hosts }, parsed.host)
}

export async function clearSession(): Promise<void> {
  if (isHarmony) {
    await harmonySecure().remove(STORAGE_KEY).catch(() => undefined)
    await harmonyLegacy().removeItem(STORAGE_KEY).catch(() => undefined)
    return
  }
  await keychain().resetGenericPassword({ service: SERVICE })
}
