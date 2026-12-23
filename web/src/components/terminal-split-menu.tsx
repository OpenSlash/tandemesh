import { useEffect, useRef, useState } from 'react'
import { Plus, Rows2, SquareTerminal, X } from 'lucide-react'
import type { TerminalSession } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'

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
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const onDown = (event: MouseEvent) => {
      if (!ref.current?.contains(event.target as Node)) setOpen(false)
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])
  const choose = (action: () => void) => () => {
    setOpen(false)
    action()
  }
  const row = 'flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-sm text-muted hover:bg-panel2 hover:text-fg'
  return (
    <div ref={ref} className="relative">
      <Button
        size="sm"
        variant="ghost"
        title={t('terminal.splitHint')}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-pressed={Boolean(splitId)}
        className={splitId ? 'bg-panel2 text-fg' : undefined}
        onClick={() => setOpen((value) => !value)}
      >
        <Rows2 className="h-3 w-3" /> {t('terminal.split')}
      </Button>
      {open && (
        <div role="menu" className="absolute right-0 top-8 z-50 max-h-80 w-64 overflow-y-auto rounded-md border border-line bg-panel p-1 shadow-lg">
          <button type="button" role="menuitem" className={row} onClick={choose(onNew)}>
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
                className={terminal.id === splitId ? `${row} bg-panel2 text-fg` : row}
                onClick={choose(() => onPick(terminal.id))}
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
            <button type="button" role="menuitem" className={`${row} mt-1 border-t border-line`} onClick={choose(() => onPick(''))}>
              <X className="h-3.5 w-3.5 shrink-0" /> {t('terminal.splitClose')}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
