import { Plus, Rows2, SquareTerminal, X } from 'lucide-react'
import type { TerminalSession } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Button } from './ui/button'
import { Menu, menuRow } from './ui/menu'

/** Shows a second terminal below this one: a new shell in the same place, or one already open. */
export function TerminalSplitMenu({
  others,
  splitId,
  describe,
  onNew,
  onPick,
}: {
  /** The other open terminals. */
  others: TerminalSession[]
  /** The one shown below, if any. */
  splitId: string
  describe: (terminal: TerminalSession) => { name: string; place: string }
  onNew: () => void
  /** With '' it puts the second terminal away, leaving its shell running. */
  onPick: (id: string) => void
}) {
  const { t } = useI18n()
  return (
    <Menu
      trigger={(props) => (
        <Button
          {...props}
          size="sm"
          variant="ghost"
          title={t('terminal.splitHint')}
          aria-label={t('terminal.split')}
          aria-pressed={Boolean(splitId)}
          className={splitId ? 'bg-panel2 text-fg' : undefined}
        >
          <Rows2 className="h-3 w-3" /> <span className="hidden @[48rem]/term:inline">{t('terminal.split')}</span>
        </Button>
      )}
    >
      <button type="button" role="menuitem" className={menuRow} onClick={onNew}>
        <Plus className="h-3.5 w-3.5 shrink-0" /> {t('terminal.splitNew')}
      </button>
      {others.map((terminal) => {
        const { name, place } = describe(terminal)
        return (
          <button
            key={terminal.id}
            type="button"
            role="menuitemradio"
            aria-checked={terminal.id === splitId}
            className={cn(menuRow, terminal.id === splitId && 'bg-panel2 text-fg')}
            onClick={() => onPick(terminal.id)}
          >
            <SquareTerminal className="h-3.5 w-3.5 shrink-0" />
            <span className="min-w-0 flex-1">
              <span className="block truncate">{name}</span>
              <span className="block truncate text-xs text-dim">{place}</span>
            </span>
          </button>
        )
      })}
      {splitId && (
        <button type="button" role="menuitem" className={cn(menuRow, 'mt-1 border-t border-line')} onClick={() => onPick('')}>
          <X className="h-3.5 w-3.5 shrink-0" /> {t('terminal.splitClose')}
        </button>
      )}
    </Menu>
  )
}
