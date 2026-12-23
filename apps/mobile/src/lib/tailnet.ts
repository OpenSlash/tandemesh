import { NativeModules, Platform, TurboModuleRegistry } from 'react-native'
import { deviceSuffix } from './device'
import { loadPreference, savePreference } from './preferences'

// The built-in Tailscale node (ios/Tailnet, pkg/mobiletailnet). It joins the
// tailnet inside the app, without the Tailscale app or the system VPN slot,
// and reaches tailnet addresses through loopback ports. The session keeps the
// plane's real tailnet address; requests are rewritten to the port here, so
// screens never see it.

export type TailnetState = 'off' | 'starting' | 'needs_login' | 'running' | 'error'

export interface TailnetStatus {
  state: TailnetState
  hostname?: string
  dnsName?: string
  addresses?: string[]
  loginUrl?: string
  error?: string
}

interface NativeTailnet {
  start(hostname: string, controlURL: string, authKey: string): Promise<void>
  status(): Promise<string>
  forward(target: string): Promise<number>
  // Not on every build yet (HarmonyOS); see wakeTailnet.
  resume?(): Promise<void>
  stop(): Promise<void>
}

// iOS registers a classic native module; HarmonyOS a C++ TurboModule.
const native = (NativeModules.TandemeshTailnet ??
  (TurboModuleRegistry.get('TandemeshTailnet') as unknown)) as NativeTailnet | undefined

const ENABLED_KEY = 'tailnet.enabled'
const CONTROL_KEY = 'tailnet.controlUrl'
const HOSTNAME_KEY = 'tailnet.hostname'

// tailnet "host:port" -> loopback "127.0.0.1:port", for this run of the node.
const routes = new Map<string, string>()

// Whether this run of the app turned the node on.
let started = false

/**
 * The node's name on the tailnet: the device kind and the device's suffix
 * (src/lib/device.ts), so every phone is told apart there, even two of the
 * same model, and matches its name on the plane. Tailscale accepts only DNS
 * labels.
 */
export function nodeHostname(kind: string, suffix: string): string {
  const label = `tandemesh-${kind}-${suffix}`.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')
  return label.slice(0, 63).replace(/-+$/, '')
}

function deviceKind(): string {
  const constants = Platform.constants as { Model?: string; interfaceIdiom?: string }
  if (Platform.OS === 'android' && constants.Model) return constants.Model
  if (Platform.OS === 'ios') return constants.interfaceIdiom === 'pad' ? 'ipad' : 'iphone'
  return Platform.OS
}

// Picked once and kept, so the device keeps its name across launches.
async function hostname(): Promise<string> {
  const saved = await loadPreference(HOSTNAME_KEY)
  if (saved) return saved
  const name = nodeHostname(deviceKind(), await deviceSuffix())
  await savePreference(HOSTNAME_KEY, name)
  return name
}

/** False on builds without the node (Android, or the native library was not built). */
export function tailnetAvailable(): boolean {
  return native !== undefined
}

export async function tailnetSettings(): Promise<{ enabled: boolean; controlUrl: string }> {
  const [enabled, controlUrl] = await Promise.all([loadPreference(ENABLED_KEY), loadPreference(CONTROL_KEY)])
  return { enabled: enabled === '1', controlUrl: controlUrl ?? '' }
}

export async function startTailnet(controlUrl: string): Promise<void> {
  if (!native) return
  await savePreference(ENABLED_KEY, '1')
  await savePreference(CONTROL_KEY, controlUrl.trim())
  started = true
  await native.start(await hostname(), controlUrl.trim(), '')
}

export async function stopTailnet(): Promise<void> {
  if (!native) return
  await savePreference(ENABLED_KEY, '0')
  routes.clear()
  started = false
  await native.stop()
}

/** Starts the node at launch when the user turned it on before. */
export async function resumeTailnet(): Promise<void> {
  if (!native) return
  const { enabled, controlUrl } = await tailnetSettings()
  if (!enabled) return
  started = true
  await native.start(await hostname(), controlUrl, '')
}

/**
 * After the app was in the background. iOS takes a suspended app's listening
 * sockets, so the loopback ports are dead: the node reopens them on the next
 * prepareTailnet and rebinds its own sockets. Without a node this must not call
 * native code at all: on Android that loads the whole Tailscale library.
 */
export async function wakeTailnet(): Promise<void> {
  if (!native?.resume || !started) return
  routes.clear()
  try {
    await native.resume()
  } catch {
    // A node that is not running has nothing to rebind; the probe reports the rest.
  }
}

export async function tailnetStatus(): Promise<TailnetStatus> {
  if (!native) return { state: 'off' }
  try {
    return JSON.parse(await native.status()) as TailnetStatus
  } catch {
    return { state: 'error' }
  }
}

const TAILNET_V4 = /^100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.\d{1,3}\.\d{1,3}$/

function parse(url: string): { scheme: string; authority: string; host: string; port: string } | null {
  const match = /^(https?|wss?):\/\/([^/?#]+)/i.exec(url.trim())
  if (!match) return null
  const scheme = match[1].toLowerCase()
  const authority = match[2]
  const colon = authority.lastIndexOf(':')
  const hasPort = colon > -1 && !authority.endsWith(']')
  const host = hasPort ? authority.slice(0, colon) : authority
  const port = hasPort ? authority.slice(colon + 1) : scheme === 'https' || scheme === 'wss' ? '443' : '80'
  return { scheme, authority, host, port }
}

/** Plain-HTTP addresses on a tailnet, which the node can carry. */
export function isTailnetUrl(url: string): boolean {
  const parsed = parse(url)
  if (!parsed || parsed.scheme === 'https' || parsed.scheme === 'wss') return false
  return TAILNET_V4.test(parsed.host) || parsed.host.toLowerCase().endsWith('.ts.net')
}

/** Whether prepareTailnet could do anything for urls; cheap and synchronous. */
export function tailnetMayRoute(urls: string[]): boolean {
  return native !== undefined && urls.some(isTailnetUrl)
}

/**
 * Opens loopback ports for the tailnet addresses among urls while the node
 * runs. Does nothing otherwise, so the addresses are probed as they are
 * (they still work with the Tailscale app).
 */
export async function prepareTailnet(urls: string[]): Promise<void> {
  if (!native) return
  const wanted = urls.filter(isTailnetUrl)
  if (wanted.length === 0) return
  if ((await settledStatus()).state !== 'running') return
  await Promise.all(
    wanted.map(async (url) => {
      const parsed = parse(url)
      if (!parsed) return
      const target = `${parsed.host}:${parsed.port}`
      if (routes.has(target)) return
      try {
        const port = await native.forward(target)
        routes.set(target, `127.0.0.1:${port}`)
      } catch {
        // The address stays unrouted and is probed directly instead.
      }
    }),
  )
}

// Right after launch the node is still connecting with its saved login, and
// the first probe would miss it; give it a moment instead.
async function settledStatus(): Promise<TailnetStatus> {
  let status = await tailnetStatus()
  for (let waited = 0; status.state === 'starting' && waited < 10000; waited += 500) {
    await new Promise<void>((resolve) => setTimeout(() => resolve(), 500))
    status = await tailnetStatus()
  }
  return status
}

/** Rewrites a tailnet address to its loopback port, if one is open. */
export function routed(url: string): string {
  if (routes.size === 0) return url
  const parsed = parse(url)
  if (!parsed) return url
  const local = routes.get(`${parsed.host}:${parsed.port}`)
  if (!local) return url
  const prefix = `${parsed.scheme}://${parsed.authority}`
  return `${parsed.scheme}://${local}${url.trim().slice(prefix.length)}`
}
