import { useEffect, useRef, type ReactNode } from 'react'
import { List, MessageSquare, Plus, SquareTerminal, X } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { Menu, menuRow } from './ui/menu'

export interface DirectTab {
  key: string
  icon: ReactNode
  name: string
  hint?: string
  /** Colour of the state dot. */
  dot: string
  /** What the dot says, in words. */
  state: string
}

/** The open conversations and terminals. Closing a tab only puts it away. */
export function DirectTabs({
  tabs,
  selected,
  onSelect,
  onClose,
  listOpen,
  onList,
  onConversation,
  onTerminal,
}: {
  tabs: DirectTab[]
  selected: string
  onSelect: (key: string) => void
  onClose: (key: string) => void
  listOpen: boolean
  onList: () => void
  onConversation: () => void
  onTerminal: () => void
}) {
  const { t } = useI18n()
  const current = useRef<HTMLDivElement>(null)
  useEffect(() => {
    current.current?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [selected, tabs.length])
  const listLabel = t(listOpen ? 'live.hideList' : 'live.showList')
  const iconButton = 'flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-muted hover:bg-panel2 hover:text-fg'
  return (
    <div className="flex h-9 shrink-0 items-center bg-panel shadow-[inset_0_-1px_0_var(--color-line)]">
      <button type="button" className={cn(iconButton, 'mx-1', listOpen && 'bg-panel2 text-fg')} title={listLabel} aria-label={listLabel} aria-expanded={listOpen} onClick={onList}>
        <List className="h-3.5 w-3.5" />
      </button>
      <div role="tablist" aria-label={t('live.openTabs')} className={cn('flex h-full min-w-0 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden', tabs.length > 0 && 'border-l border-line')}>
        {tabs.map((tab) => {
          const active = tab.key === selected
          return (
            <div
              key={tab.key}
              ref={active ? current : undefined}
              className={cn(
                'group flex h-full min-w-[110px] max-w-[200px] shrink-0 items-center border-r border-line text-sm',
                // The current one is joined to the page below it.
                active ? 'bg-bg text-fg shadow-[inset_0_2px_0_var(--color-fg)]' : 'border-b text-muted hover:bg-panel2 hover:text-fg',
              )}
              onAuxClick={(event) => {
                if (event.button === 1) onClose(tab.key)
              }}
            >
              <button
                type="button"
                role="tab"
                aria-selected={active}
                title={[tab.name, tab.hint, tab.state].filter(Boolean).join(' · ')}
                className="flex h-full min-w-0 flex-1 items-center gap-1.5 pl-2.5"
                onClick={() => onSelect(tab.key)}
              >
                {tab.icon}
                <span className="truncate">{tab.name}</span>
                <span role="img" aria-label={tab.state} className={cn('h-1.5 w-1.5 shrink-0 rounded-full', tab.dot)} />
              </button>
              <button
                type="button"
                title={t('live.closeTab')}
                aria-label={`${t('live.closeTab')}: ${tab.name}`}
                className={cn('mx-1.5 rounded p-0.5 hover:bg-line2 hover:text-fg focus-visible:opacity-100 group-hover:opacity-100', !active && 'opacity-0')}
                onClick={() => onClose(tab.key)}
              >
                <X className="h-3 w-3" />
              </button>
            </div>
          )
        })}
      </div>
      <Menu
        align={tabs.length > 2 ? 'right' : 'left'}
        className="w-48"
        trigger={(props) => (
          <button type="button" {...props} className={cn(iconButton, 'mx-1')} title={t('live.openNew')} aria-label={t('live.openNew')}>
            <Plus className="h-3.5 w-3.5" />
          </button>
        )}
      >
        <button type="button" role="menuitem" className={menuRow} onClick={onConversation}>
          <MessageSquare className="h-3.5 w-3.5 shrink-0" /> {t('live.newTitle')}
        </button>
        <button type="button" role="menuitem" className={menuRow} onClick={onTerminal}>
          <SquareTerminal className="h-3.5 w-3.5 shrink-0" /> {t('live.newTerminalTitle')}
        </button>
      </Menu>
    </div>
  )
}
