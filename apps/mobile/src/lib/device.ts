import { NativeModules, Platform, TurboModuleRegistry } from 'react-native'
import { loadPreference, savePreference } from './preferences'

// What the phone is called on the plane's device list. A user-given name where the
// platform shares it (Android), otherwise the model and a short suffix so two phones of
// the same model are told apart. The suffix is the one in the phone's tailnet name, so
// both lists point at the same phone.

interface DeviceInfo {
  // The name the user gave the phone; Android only.
  name?: string
  // A market name ("Xiaomi 14", "HUAWEI Mate 60 Pro"), or on iOS an identifier ("iPhone13,1").
  model?: string
}

interface NativeDevice {
  info(): Promise<DeviceInfo>
  showTerminalKeyboard?(): void | Promise<void>
  setScreenAwake?(enabled: boolean): void | Promise<void>
}

// iOS and Android register a classic native module; HarmonyOS a TurboModule.
// Looked up when needed, not at import, as the other modules import this one.
function nativeDevice(): NativeDevice | undefined {
  return (NativeModules.TandemeshDevice ?? (TurboModuleRegistry.get('TandemeshDevice') as unknown)) as
    | NativeDevice
    | undefined
}

// HarmonyOS applies window changes asynchronously. Do not let an earlier
// enable finish after the app has already requested a release.
let windowChange = Promise.resolve()
export function setScreenAwake(enabled: boolean) {
  windowChange = windowChange.then(() => nativeDevice()?.setScreenAwake?.(enabled))
    .catch(() => console.warn('Could not update the screen idle timer'))
}

export function showTerminalKeyboard() {
  if (Platform.OS !== 'android' && (Platform.OS as string) !== 'harmony') return
  // Harmony can detach the IME while the focus acknowledgement is in flight.
  nativeDevice()?.showTerminalKeyboard?.()?.catch(() => console.warn('Terminal input is no longer focused'))
}

const SUFFIX_KEY = 'device.suffix'

// iPhones that run iOS 15.1 or later. Unknown identifiers, such as models newer than
// this list, fall back to "iPhone"; iPads all read as "iPad".
const IPHONES: Record<string, string> = {
  'iPhone8,1': 'iPhone 6s',
  'iPhone8,2': 'iPhone 6s Plus',
  'iPhone8,4': 'iPhone SE',
  'iPhone9,1': 'iPhone 7',
  'iPhone9,3': 'iPhone 7',
  'iPhone9,2': 'iPhone 7 Plus',
  'iPhone9,4': 'iPhone 7 Plus',
  'iPhone10,1': 'iPhone 8',
  'iPhone10,4': 'iPhone 8',
  'iPhone10,2': 'iPhone 8 Plus',
  'iPhone10,5': 'iPhone 8 Plus',
  'iPhone10,3': 'iPhone X',
  'iPhone10,6': 'iPhone X',
  'iPhone11,2': 'iPhone XS',
  'iPhone11,4': 'iPhone XS Max',
  'iPhone11,6': 'iPhone XS Max',
  'iPhone11,8': 'iPhone XR',
  'iPhone12,1': 'iPhone 11',
  'iPhone12,3': 'iPhone 11 Pro',
  'iPhone12,5': 'iPhone 11 Pro Max',
  'iPhone12,8': 'iPhone SE',
  'iPhone13,1': 'iPhone 12 mini',
  'iPhone13,2': 'iPhone 12',
  'iPhone13,3': 'iPhone 12 Pro',
  'iPhone13,4': 'iPhone 12 Pro Max',
  'iPhone14,4': 'iPhone 13 mini',
  'iPhone14,5': 'iPhone 13',
  'iPhone14,2': 'iPhone 13 Pro',
  'iPhone14,3': 'iPhone 13 Pro Max',
  'iPhone14,6': 'iPhone SE',
  'iPhone14,7': 'iPhone 14',
  'iPhone14,8': 'iPhone 14 Plus',
  'iPhone15,2': 'iPhone 14 Pro',
  'iPhone15,3': 'iPhone 14 Pro Max',
  'iPhone15,4': 'iPhone 15',
  'iPhone15,5': 'iPhone 15 Plus',
  'iPhone16,1': 'iPhone 15 Pro',
  'iPhone16,2': 'iPhone 15 Pro Max',
  'iPhone17,3': 'iPhone 16',
  'iPhone17,4': 'iPhone 16 Plus',
  'iPhone17,1': 'iPhone 16 Pro',
  'iPhone17,2': 'iPhone 16 Pro Max',
  'iPhone17,5': 'iPhone 16e',
  'iPhone18,3': 'iPhone 17',
  'iPhone18,4': 'iPhone Air',
  'iPhone18,1': 'iPhone 17 Pro',
  'iPhone18,2': 'iPhone 17 Pro Max',
}

/** A readable model: iOS identifiers become names; other platforms' names pass through. */
export function modelName(model: string | undefined, fallback: string): string {
  const value = (model ?? '').trim()
  if (!value) return fallback
  if (value.startsWith('iPhone')) return IPHONES[value] ?? 'iPhone'
  if (value.startsWith('iPad')) return 'iPad'
  return value
}

/** The default name: the user's own when there is one, else the model and the suffix. */
export function pairingName(info: DeviceInfo, suffix: string, fallback: string): string {
  const name = info.name?.trim()
  if (name) return name
  return `${modelName(info.model, fallback)} · ${suffix}`
}

function fallbackKind(): string {
  const constants = Platform.constants as { Model?: string; interfaceIdiom?: string }
  if (Platform.OS === 'ios') return constants.interfaceIdiom === 'pad' ? 'iPad' : 'iPhone'
  if (Platform.OS === 'android') return constants.Model || 'Android'
  return (Platform.OS as string) === 'harmony' ? 'HarmonyOS' : Platform.OS
}

/** Four characters picked once and kept, so the phone keeps its names across launches. */
export async function deviceSuffix(): Promise<string> {
  const saved = await loadPreference(SUFFIX_KEY)
  if (saved) return saved
  const suffix = Math.random().toString(36).slice(2, 6).padEnd(4, '0')
  await savePreference(SUFFIX_KEY, suffix)
  return suffix
}

export async function defaultDeviceName(): Promise<string> {
  const native = nativeDevice()
  const [info, suffix] = await Promise.all([
    native ? native.info().catch(() => ({}) as DeviceInfo) : Promise.resolve({} as DeviceInfo),
    deviceSuffix(),
  ])
  return pairingName(info, suffix, fallbackKind())
}
