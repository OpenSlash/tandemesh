import type { DesktopPlane } from './desktop'

/** Where a browser reaches the ports previews are served on. */
export interface PreviewHost {
  protocol: string
  hostname: string
  /** Another site than this page: a frame would not get its cookie. */
  foreign: boolean
}

/**
 * A preview has a port of its own next to the plane's, so only an address
 * that leads to the plane's own host works. One behind a TLS proxy or this
 * desktop's own Tailscale node leads to a single port: undefined.
 */
export function previewHost(page: { protocol: string; hostname: string }, desktop?: DesktopPlane | null): PreviewHost | undefined {
  if (desktop?.mode === 'remote') {
    if (desktop.remoteTailscale?.enabled || !desktop.url) return undefined
    const url = new URL(desktop.url)
    return direct(url) ? { protocol: url.protocol, hostname: url.hostname, foreign: true } : undefined
  }
  return direct(page) ? { protocol: page.protocol, hostname: page.hostname, foreign: false } : undefined
}

// The plane itself speaks TLS only as a Tailscale node, on its previews too.
const direct = ({ protocol, hostname }: { protocol: string; hostname: string }) => protocol === 'http:' || hostname.endsWith('.ts.net')

/** A port typed on its own or within an address, such as localhost:5173/docs. */
export function parsePreviewTarget(text: string): { port: number; path: string } | undefined {
  const match = /^(?:https?:\/\/)?(?:(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1?\]):|:)?(\d{1,5})(\/.*)?$/i.exec(text.trim())
  const port = Number(match?.[1])
  return port >= 1 && port <= 65535 ? { port, path: match?.[2] ?? '/' } : undefined
}
