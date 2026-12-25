import { createContext, useContext, useEffect, useRef, useState } from 'react'
import type { DotTone } from '../components/HostIcons'

/** One entry of a page's menu. `symbol` is its SF Symbol on iOS; `icon` names the lucide icon elsewhere. */
export interface PageMenuItem {
  key: string
  label: string
  symbol: string
  icon: 'search' | 'copy' | 'changes' | 'preview' | 'zoomIn' | 'zoomOut' | 'awake' | 'sidebar' | 'close' | 'switch' | 'details'
  disabled?: boolean
  destructive?: boolean
  // Text size changes step by step, so its entries keep the menu open.
  keepOpen?: boolean
  checked?: boolean
}

/** The control beside the menu: take or hand back the keyboard, start again, or reconnect. */
export interface PagePrimary {
  kind: 'take' | 'release' | 'reopen' | 'reconnect'
  label: string
}

/** What the header shows: the session's name over its state, and its controls. */
export interface PageHeaderView {
  title: string
  status?: { tone: DotTone; text: string }
  primary?: PagePrimary
  connecting?: boolean
  menuLabel: string
  menu: PageMenuItem[]
}

export interface PageHeaderState extends PageHeaderView {
  onPrimary: () => void
  onPick: (key: string) => void
  // Where the header cannot hold a menu itself, the page opens its own under the header.
  onMenu: () => void
}

/**
 * Where a terminal or a chat puts its name and controls: the page header, level
 * with the back button, alike for all of them.
 */
export const PageHeader = createContext<((state: PageHeaderState | null) => void) | null>(null)

/** Shows the view in the page header. Returns the header and whether the page must draw its menu. */
export function usePageHeader(view: PageHeaderView, on: { pick: (key: string) => void; primary?: () => void; menu?: () => void }) {
  const setHeader = useContext(PageHeader)
  const [menuOpen, setMenuOpen] = useState(false)
  // The header keeps the latest handlers through a ref, so it changes only when what it shows does.
  const handlers = useRef(on)
  handlers.current = on
  const header: PageHeaderState = {
    ...view,
    onPrimary: () => handlers.current.primary?.(),
    onPick: (key) => {
      if (!view.menu.find((item) => item.key === key)?.keepOpen) setMenuOpen(false)
      handlers.current.pick(key)
    },
    onMenu: () => {
      handlers.current.menu?.()
      setMenuOpen((open) => !open)
    },
  }
  const shown = JSON.stringify(view)
  useEffect(() => {
    setHeader?.(header)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [setHeader, shown])
  useEffect(() => () => setHeader?.(null), [setHeader])
  return { header, inHeader: setHeader !== null, menuOpen, closeMenu: () => setMenuOpen(false) }
}
