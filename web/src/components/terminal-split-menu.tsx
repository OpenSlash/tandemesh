import { Plus, Rows2, SquareTerminal, X } from 'lucide-react'
import type { TerminalSession } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from './ui/dropdown-menu'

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
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          size="icon"
          variant="ghost"
          title={t('terminal.splitHint')}
          aria-label={t('terminal.split')}
          aria-pressed={Boolean(splitId)}
          className={splitId ? 'bg-panel2 text-fg' : undefined}
        >
          <Rows2 className="h-3.5 w-3.5" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={onNew}>
          <Plus className="h-3.5 w-3.5" /> {t('terminal.splitNew')}
        </DropdownMenuItem>
        {others.map((terminal) => {
          const { name, place } = describe(terminal)
          return (
            <DropdownMenuItem key={terminal.id} role="menuitemradio" aria-checked={terminal.id === splitId} onSelect={() => onPick(terminal.id)}>
              <SquareTerminal className="h-3.5 w-3.5" />
              <span className="min-w-0 flex-1">
                <span className="block truncate">{name}</span>
                <span className="block truncate text-xs text-dim">{place}</span>
              </span>
            </DropdownMenuItem>
          )
        })}
        {splitId && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => onPick('')}>
              <X className="h-3.5 w-3.5" /> {t('terminal.splitClose')}
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
