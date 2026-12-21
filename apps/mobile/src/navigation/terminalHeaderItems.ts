import type { NativeStackHeaderItem } from '@react-navigation/native-stack'
import type { TerminalHeaderState, TerminalPrimary } from '../lib/TerminalHeader'

type Symbol = Extract<NonNullable<NativeStackHeaderItem & { icon?: unknown }>['icon'], { type: 'sfSymbol' }>['name']

const PRIMARY_SYMBOLS: Record<TerminalPrimary['kind'], string> = {
  take: 'hand.raised', release: 'hand.raised.fill', reopen: 'arrow.counterclockwise', reconnect: 'arrow.clockwise',
}

/**
 * The terminal's header controls as iOS bar items: its main control and the
 * command menu, each in a glass capsule of its own, and the menu a system one.
 */
export function terminalHeaderItems(header: TerminalHeaderState): NativeStackHeaderItem[] {
  const symbol = (name: string) => ({ type: 'sfSymbol' as const, name: name as Symbol })
  const items: NativeStackHeaderItem[] = []
  if (header.primary) {
    items.push({
      type: 'button',
      label: header.primary.label,
      accessibilityLabel: header.primary.label,
      icon: symbol(PRIMARY_SYMBOLS[header.primary.kind]),
      selected: header.primary.kind === 'release',
      sharesBackground: false,
      onPress: header.onPrimary,
    })
  }
  items.push({
    type: 'menu',
    label: header.menuLabel,
    accessibilityLabel: header.menuLabel,
    icon: symbol('command'),
    sharesBackground: false,
    menu: {
      items: header.menu.map((item) => ({
        type: 'action' as const,
        label: item.label,
        icon: symbol(item.symbol),
        disabled: item.disabled,
        destructive: item.destructive,
        keepsMenuPresented: item.keepOpen,
        state: item.checked === undefined ? undefined : item.checked ? 'on' as const : 'off' as const,
        onPress: () => header.onPick(item.key),
      })),
    },
  })
  return items
}
