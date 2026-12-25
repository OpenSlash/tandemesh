/** A port typed on its own or within an address, such as localhost:5173/docs. */
export function parsePreviewTarget(text: string): { port: number; path: string } | undefined {
  const match = /^(?:https?:\/\/)?(?:(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1?\]):|:)?(\d{1,5})(\/.*)?$/i.exec(text.trim())
  const port = Number(match?.[1])
  return port >= 1 && port <= 65535 ? { port, path: match?.[2] ?? '/' } : undefined
}

/**
 * The address of a port next to the plane's own. The plane speaks TLS only
 * as a Tailscale node; any other https address is a proxy that leads to one
 * port, so a preview behind it cannot be reached: undefined.
 */
export function previewBase(plane: string, listenPort: number): string | undefined {
  const match = /^(https?):\/\/(?:[^/@]*@)?(\[[^\]]+\]|[^/:?#]+)/i.exec(plane.trim())
  if (!match) return undefined
  const [scheme, host] = [match[1].toLowerCase(), match[2].toLowerCase()]
  if (scheme === 'https' && !host.endsWith('.ts.net')) return undefined
  return `${scheme}://${host}:${listenPort}`
}
