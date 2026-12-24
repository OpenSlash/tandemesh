import { useState } from 'react'
import { Settings2 } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { Button } from './ui/button'
import { Checkbox } from './ui/checkbox'
import { Popover, PopoverContent, PopoverTrigger } from './ui/popover'

/** The columns a person chose for a table, kept in this browser. */
export function useColumns<K extends string>(storageKey: string, all: readonly K[], initial: readonly K[]) {
  const [chosen, setChosen] = useState<K[]>(() => {
    try {
      const stored: unknown = JSON.parse(window.localStorage.getItem(storageKey) ?? 'null')
      if (Array.isArray(stored)) return all.filter((key) => stored.includes(key))
    } catch {
      // Malformed or unavailable storage: the default columns.
    }
    return [...initial]
  })
  const save = (next: readonly K[]) => {
    // The order is the table's, not that of the clicks.
    const columns = all.filter((key) => next.includes(key))
    setChosen(columns)
    try {
      window.localStorage.setItem(storageKey, JSON.stringify(columns))
    } catch {
      // Without storage the choice lasts until the page is left.
    }
  }
  return { chosen, save, reset: () => save(initial) }
}

/** A button listing a table's columns, to show or hide each. */
export function ColumnChooser<K extends string>({
  columns,
  chosen,
  onChange,
  onReset,
}: {
  columns: readonly { key: K; label: string }[]
  chosen: readonly K[]
  onChange: (chosen: K[]) => void
  onReset: () => void
}) {
  const { t } = useI18n()
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button size="sm" variant="ghost" className="border border-line px-2 text-sm font-normal hover:bg-transparent">
          <Settings2 className="h-3.5 w-3.5" />
          {t('tasks.columns')}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-[190px] p-1.5">
        {columns.map(({ key, label }) => (
          <label key={key} className="flex h-7 cursor-pointer items-center gap-2 rounded px-2 text-sm hover:bg-panel2">
            <Checkbox
              checked={chosen.includes(key)}
              onChange={(on) => onChange(on ? [...chosen, key] : chosen.filter((entry) => entry !== key))}
            />
            {label}
          </label>
        ))}
        <button
          type="button"
          onClick={onReset}
          className="mt-1 w-full rounded border-t border-line px-2 pb-1 pt-2 text-left text-sm text-muted hover:text-fg"
        >
          {t('tasks.columnsReset')}
        </button>
      </PopoverContent>
    </Popover>
  )
}
