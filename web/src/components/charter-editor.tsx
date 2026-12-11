import { useEffect, useRef, useState } from 'react'
import { useI18n } from '../lib/i18n'
import { confirmAction } from './ui/ask'
import { Textarea } from './ui/textarea'
import { isComposing } from '../lib/utils'

/** A member that can be mentioned in a group's charter. */
export interface CharterMember {
  id: string
  name: string
}

// Mentions are stored as <@agentId> so they survive a rename; the editor shows @Name.
const STORED = /<@([A-Za-z0-9_-]+)>/g

export function charterToDisplay(stored: string, nameOf: (id: string) => string): string {
  return stored.replace(STORED, (_, id: string) => `@${nameOf(id)}`)
}

function toStored(display: string, members: CharterMember[]): string {
  // Longest names first, so "Fix Bot" wins over "Fix".
  const sorted = [...members].filter((m) => m.name).sort((a, b) => b.name.length - a.name.length)
  let out = display
  for (const m of sorted) {
    const escaped = m.name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    out = out.replace(new RegExp(`@${escaped}(?![\\p{L}\\p{N}_-])`, 'gu'), `<@${m.id}>`)
  }
  // A mention shown by id (its agent is gone or not loaded) stays a mention.
  return out.replace(/(?<!<)@(agt_[A-Za-z0-9]+)/g, '<@$1>')
}

/** Ids mentioned in a stored charter. */
export function charterMentions(stored: string): string[] {
  return [...new Set([...stored.matchAll(STORED)].map((m) => m[1]))]
}

/**
 * Edits a group's charter. Typing @ offers the group's members; mentions are
 * saved by agent id, and named members who left the group are flagged.
 */
export function CharterEditor({
  value,
  onChange,
  members,
  nameOf,
  className,
  rows,
  placeholder,
}: {
  value: string
  onChange: (stored: string) => void
  members: CharterMember[]
  nameOf: (id: string) => string
  className?: string
  rows?: number
  placeholder?: string
}) {
  const { t } = useI18n()
  const ref = useRef<HTMLTextAreaElement>(null)
  const [display, setDisplay] = useState(() => charterToDisplay(value, nameOf))
  const [query, setQuery] = useState<string | null>(null)
  const [active, setActive] = useState(0)

  // Follow the stored value when it changes from outside (another group, a
  // save), and redraw mentions once members' names arrive or change.
  const names = members.map((m) => `${m.id}:${m.name}`).join('|')
  const shownNames = useRef(names)
  useEffect(() => {
    if (shownNames.current !== names || toStored(display, members) !== value) {
      shownNames.current = names
      setDisplay(charterToDisplay(value, nameOf))
    }
  }, [value, names])

  const update = (next: string) => {
    setDisplay(next)
    onChange(toStored(next, members))
  }
  const trackQuery = (el: HTMLTextAreaElement) => {
    const before = el.value.slice(0, el.selectionStart)
    const match = /(?:^|\s)@([^\s@]*)$/.exec(before)
    setQuery(match ? match[1] : null)
    setActive(0)
  }
  const options = query === null ? [] : members.filter((m) => m.name.toLowerCase().includes(query.toLowerCase()))
  const pick = (member: CharterMember) => {
    const el = ref.current
    if (!el || query === null) return
    const caret = el.selectionStart
    const start = caret - query.length - 1
    const next = `${display.slice(0, start)}@${member.name} ${display.slice(caret)}`
    update(next)
    setQuery(null)
    const at = start + member.name.length + 2
    requestAnimationFrame(() => {
      el.focus()
      el.setSelectionRange(at, at)
    })
  }
  const fillTemplate = async () => {
    if (display.trim() && !(await confirmAction({ action: t('groups.charterTemplate'), message: t('groups.charterReplace') }))) return
    const lines = members.map((m) => `- @${m.name}: `)
    update(`${t('groups.charterTemplateGoal')}\n\n${t('groups.charterTemplateDuties')}\n${lines.join('\n')}\n\n${t('groups.charterTemplateRules')}\n- `)
  }
  const memberIds = new Set(members.map((m) => m.id))
  const gone = charterMentions(value).filter((id) => !memberIds.has(id))

  return (
    <div className="relative">
      <Textarea
        ref={ref}
        className={className}
        rows={rows}
        value={display}
        placeholder={placeholder}
        onChange={(e) => {
          update(e.target.value)
          trackQuery(e.target)
        }}
        onClick={(e) => trackQuery(e.currentTarget)}
        onBlur={() => setTimeout(() => setQuery(null), 150)}
        onKeyDown={(e) => {
          if (options.length === 0 || isComposing(e)) return
          if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault()
            setActive((i) => (i + (e.key === 'ArrowDown' ? 1 : options.length - 1)) % options.length)
          } else if (e.key === 'Enter' || e.key === 'Tab') {
            e.preventDefault()
            pick(options[Math.min(active, options.length - 1)])
          } else if (e.key === 'Escape') {
            e.stopPropagation()
            setQuery(null)
          }
        }}
      />
      {options.length > 0 && (
        <div role="listbox" className="absolute left-0 z-50 mt-1 max-h-48 w-56 overflow-y-auto rounded-md border border-line2 bg-panel py-1 shadow-lg">
          {options.map((m, i) => (
            <button
              key={m.id}
              type="button"
              role="option"
              aria-selected={i === active}
              onMouseDown={(e) => {
                e.preventDefault()
                pick(m)
              }}
              className={`block w-full truncate px-2 py-1 text-left text-[12px] ${i === active ? 'bg-panel2 text-fg' : 'text-fg/90'}`}
            >
              @{m.name}
            </button>
          ))}
        </div>
      )}
      <div className="mt-1 flex flex-wrap items-center gap-2 text-[10.5px] text-muted/70">
        <span>{t('groups.charterMentionHint')}</span>
        {members.length > 0 && (
          <button type="button" className="rounded border border-line2 px-1.5 py-0.5 text-muted hover:bg-panel2 hover:text-fg" onClick={fillTemplate}>
            {t('groups.charterTemplate')}
          </button>
        )}
      </div>
      {gone.length > 0 && (
        <p className="mt-1 text-[10.5px] text-warn">{t('groups.charterGone', { names: gone.map((id) => `@${nameOf(id)}`).join(', ') })}</p>
      )}
    </div>
  )
}
