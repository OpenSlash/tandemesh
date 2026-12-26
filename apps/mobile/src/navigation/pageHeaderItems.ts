import type { NativeStackHeaderItem } from '@react-navigation/native-stack'
import type { PageHeaderState, PagePrimary } from '../lib/PageHeader'

type Symbol = Extract<NonNullable<NativeStackHeaderItem & { icon?: unknown }>['icon'], { type: 'sfSymbol' }>['name']

const PRIMARY_SYMBOLS: Record<PagePrimary['kind'], string> = {
  take: 'hand.raised', release: 'hand.raised.fill', reopen: 'arrow.counterclockwise', reconnect: 'arrow.clockwise',
}

/**
 * A page's header controls as iOS bar items: its main control and its
 * menu, each in a glass capsule of its own, and the menu a system one.
 */
export function pageHeaderItems(header: PageHeaderState): NativeStackHeaderItem[] {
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
  if (header.menu.length > 0) items.push({
    type: 'menu',
    label: header.menuLabel,
    accessibilityLabel: header.menuLabel,
    icon: symbol('ellipsis'),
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
