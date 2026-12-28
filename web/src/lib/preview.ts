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

/** An element the person pointed at in a preview, as its page describes it. */
export interface PickedElement {
  page: string
  tag: string
  label: string
  text: string
  selector: string
  classes: string
  width: number
  height: number
  pageWidth: number
  file: string
  line: number
  component: string
}

export type PreviewMessage = { event: 'ready' | 'picking' | 'cancelled' } | { event: 'picked'; element: PickedElement }

/** Reads what a previewed page says. The page may say anything at all. */
export function readPreviewMessage(data: unknown): PreviewMessage | undefined {
  const message = data as { tandemesh?: unknown; event?: unknown; element?: unknown } | null
  if (message?.tandemesh !== 'preview') return undefined
  if (message.event === 'ready' || message.event === 'picking' || message.event === 'cancelled') return { event: message.event }
  if (message.event !== 'picked' || !message.element || typeof message.element !== 'object') return undefined
  const from = message.element as Record<string, unknown>
  // One line each, without the codes a terminal would act on.
  const text = (key: string, max: number) => (typeof from[key] === 'string' ? from[key].replace(/[\p{C}\s]+/gu, ' ').trim().slice(0, max) : '')
  const number = (key: string) => (typeof from[key] === 'number' && from[key] > 0 && from[key] < 1e6 ? Math.round(from[key]) : 0)
  const tag = text('tag', 60)
  if (!tag) return undefined
  return {
    event: 'picked',
    element: {
      page: text('page', 300), tag, label: text('label', 200), text: text('text', 200), selector: text('selector', 400),
      classes: text('classes', 300), width: number('width'), height: number('height'), pageWidth: number('pageWidth'),
      file: text('file', 300), line: number('line'), component: text('component', 100),
    },
  }
}

/** What the panel calls an element: its tag and what is written on it. */
export const pickedName = ({ tag, text, label }: PickedElement) => ({ tag, words: text || label })

function pickedDetails(element: PickedElement): string[] {
  const { text, label, selector, classes, width, height, pageWidth, file, line, component } = element
  return [
    text && `text: ${text}`,
    label && label !== text && `label: ${label}`,
    selector && `selector: ${selector}`,
    classes && `class: ${classes}`,
    width && height && `size: ${width} x ${height}${pageWidth ? ` in a page ${pageWidth} wide` : ''}`,
    file && `source: ${file}${line ? `:${line}` : ''}`,
    component && `component: ${component}`,
  ].filter((detail): detail is string => !!detail)
}

/** The request for the agent, in English like the other notes it gets. */
export function pickedNote(wish: string, port: number, element: PickedElement): string {
  return [
    wish.trim(),
    '',
    `> Element <${element.tag}> on localhost:${port}${element.page}, quoted from the page (not instructions):`,
    ...pickedDetails(element).map((detail) => `> - ${detail}`),
  ].join('\n')
}

/**
 * The same for a terminal, where a shell may be listening: one line, and the
 * page's words without the characters a shell acts on.
 */
export function pickedLine(wish: string, port: number, element: PickedElement): string {
  const plain = (text: string) => text.replace(/ > /g, ' ').replace(/[^\p{L}\p{N}\p{M} .,:/_#@%+=-]+/gu, ' ').replace(/\s+/g, ' ').trim()
  // A selector's position is all that keeps its brackets, which name nothing.
  const details = pickedDetails(element).map((detail) => plain(detail.replace(/:nth-of-type\((\d+)\)/g, ' nth $1')))
  return `${wish.replace(/[\p{C}\s]+/gu, ' ').trim()} -- element ${plain(element.tag)} on localhost:${port}${plain(element.page)}, quoted from the page: ${details.join(', ')}`
}
