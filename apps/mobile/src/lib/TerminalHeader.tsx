import { createContext } from 'react'

/** One entry of the terminal's command menu. `symbol` is its SF Symbol on iOS; `icon` names the lucide icon elsewhere. */
export interface TerminalMenuItem {
  key: string
  label: string
  symbol: string
  icon: 'search' | 'copy' | 'changes' | 'preview' | 'zoomIn' | 'zoomOut' | 'awake' | 'sidebar' | 'close'
  disabled?: boolean
  destructive?: boolean
  // Text size changes step by step, so its entries keep the menu open.
  keepOpen?: boolean
  checked?: boolean
}

/** The control beside the menu: take or hand back the keyboard, start again, or reconnect. */
export interface TerminalPrimary {
  kind: 'take' | 'release' | 'reopen' | 'reconnect'
  label: string
}

export interface TerminalHeaderState {
  primary?: TerminalPrimary
  connecting: boolean
  menuLabel: string
  menu: TerminalMenuItem[]
  onPrimary: () => void
  onPick: (key: string) => void
  // Where the header cannot hold a menu itself, the terminal opens its own under the header.
  onMenu: () => void
}

/**
 * Where a terminal puts its controls: the page header, level with the back
 * button. Without a header to hold them, the terminal shows them above itself.
 */
export const TerminalHeader = createContext<((state: TerminalHeaderState | null) => void) | null>(null)
