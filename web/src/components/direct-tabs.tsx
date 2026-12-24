import { useEffect, useRef, type MouseEvent, type ReactNode } from 'react'
import { MessageSquare, Plus, SquareTerminal, X } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { cn } from '../lib/utils'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from './ui/dropdown-menu'
import { RenameInput } from './ui/rename-input'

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
  onMenu,
  renaming,
  onRename,
  onRenamed,
  others,
  onConversation,
  onTerminal,
}: {
  tabs: DirectTab[]
  selected: string
  onSelect: (key: string) => void
  onClose: (key: string) => void
  onMenu: (event: MouseEvent, key: string) => void
  /** The tab whose name is being edited. */
  renaming: string
  onRename: (key: string) => void
  onRenamed: (key: string, name: string | null) => void
  /** What has no tab: the + menu brings it back. */
  others: DirectTab[]
  onConversation: () => void
  onTerminal: () => void
}) {
  const { t } = useI18n()
  const current = useRef<HTMLDivElement>(null)
  useEffect(() => {
    current.current?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [selected, tabs.length])
  const iconButton = 'flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-muted hover:bg-panel2 hover:text-fg'
  return (
    <div className="flex h-9 shrink-0 items-center bg-panel shadow-[inset_0_-1px_0_var(--color-line)]">
      <div role="tablist" aria-label={t('live.openTabs')} className="flex h-full min-w-0 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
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
              onContextMenu={(event) => onMenu(event, tab.key)}
              onAuxClick={(event) => {
                if (event.button === 1) onClose(tab.key)
              }}
            >
              {renaming === tab.key ? (
                <span className="flex h-full min-w-0 flex-1 items-center gap-1.5 pl-2.5">
                  {tab.icon}
                  <RenameInput value={tab.name} label={t('live.rename')} onDone={(name) => onRenamed(tab.key, name)} />
                </span>
              ) : <button
                type="button"
                role="tab"
                aria-selected={active}
                title={[tab.name, tab.hint, tab.state].filter(Boolean).join(' · ')}
                className="flex h-full min-w-0 flex-1 items-center gap-1.5 pl-2.5"
                onClick={() => onSelect(tab.key)}
                onDoubleClick={() => onRename(tab.key)}
              >
                {tab.icon}
                <span className="truncate">{tab.name}</span>
                <span role="img" aria-label={tab.state} className={cn('h-1.5 w-1.5 shrink-0 rounded-full', tab.dot)} />
              </button>}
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
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button type="button" className={cn(iconButton, 'mx-1')} title={t('live.openNew')} aria-label={t('live.openNew')}>
            <Plus className="h-3.5 w-3.5" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          <DropdownMenuItem onSelect={onConversation}>
            <MessageSquare className="h-3.5 w-3.5" /> {t('live.newTitle')}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={onTerminal}>
            <SquareTerminal className="h-3.5 w-3.5" /> {t('live.newTerminalTitle')}
          </DropdownMenuItem>
          {others.length > 0 && <DropdownMenuSeparator />}
          {others.length > 0 && <DropdownMenuLabel>{t('live.notInTabs')}</DropdownMenuLabel>}
          {others.map((item) => (
            <DropdownMenuItem key={item.key} title={item.hint} onSelect={() => onSelect(item.key)}>
              {item.icon}
              <span className="min-w-0 flex-1 truncate">{item.name}</span>
              <span role="img" aria-label={item.state} title={item.state} className={cn('h-1.5 w-1.5 shrink-0 rounded-full', item.dot)} />
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  )
}
