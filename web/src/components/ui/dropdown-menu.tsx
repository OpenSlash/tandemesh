import { useEffect, useRef, type ComponentProps, type ReactNode } from 'react'
import { DropdownMenu as MenuPrimitive } from 'radix-ui'
import { cn } from '../../lib/utils'

export const DropdownMenu = MenuPrimitive.Root
export const DropdownMenuTrigger = MenuPrimitive.Trigger

export function DropdownMenuContent({ className, sideOffset = 4, ...props }: ComponentProps<typeof MenuPrimitive.Content>) {
  return (
    <MenuPrimitive.Portal>
      <MenuPrimitive.Content
        data-slot="dropdown-menu-content"
        sideOffset={sideOffset}
        collisionPadding={4}
        // The button takes the focus back, unless what was chosen has put it somewhere.
        onCloseAutoFocus={(event) => {
          if (document.activeElement !== document.body) event.preventDefault()
        }}
        className={cn(
          'z-50 max-h-[min(20rem,var(--radix-dropdown-menu-content-available-height))] w-64 origin-(--radix-dropdown-menu-content-transform-origin) overflow-y-auto rounded-md border border-line bg-panel p-1 shadow-md',
          'data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95',
          className,
        )}
        {...props}
      />
    </MenuPrimitive.Portal>
  )
}

export function DropdownMenuItem({ className, danger, onSelect, ...props }: Omit<ComponentProps<typeof MenuPrimitive.Item>, 'onSelect'> & {
  danger?: boolean
  onSelect: () => void
}) {
  return (
    <MenuPrimitive.Item
      data-slot="dropdown-menu-item"
      // Once the menu is gone: until then it holds the focus that a field or dialog opened here needs.
      onSelect={() => setTimeout(onSelect)}
      className={cn(
        'flex cursor-default select-none items-center gap-2 rounded-sm px-2 py-1.5 text-sm text-muted outline-none [&_svg]:shrink-0',
        'focus:bg-panel2 focus:text-fg aria-checked:bg-panel2 aria-checked:text-fg data-[disabled]:pointer-events-none data-[disabled]:opacity-50',
        danger && 'text-err focus:text-err',
        className,
      )}
      {...props}
    />
  )
}

export function DropdownMenuLabel({ className, ...props }: ComponentProps<typeof MenuPrimitive.Label>) {
  return <MenuPrimitive.Label data-slot="dropdown-menu-label" className={cn('px-2 py-1 text-xs text-dim', className)} {...props} />
}

export function DropdownMenuSeparator() {
  return <MenuPrimitive.Separator data-slot="dropdown-menu-separator" className="-mx-1 my-1 h-px bg-line" />
}

/** The actions for what was right-clicked, at the pointer. */
export function ContextMenu({ at, onClose, children }: { at: { x: number; y: number }; onClose: () => void; children: ReactNode }) {
  const close = useRef(onClose)
  close.current = onClose
  useEffect(() => {
    const onLeave = () => close.current()
    window.addEventListener('blur', onLeave)
    return () => window.removeEventListener('blur', onLeave)
  }, [])
  return (
    <DropdownMenu open onOpenChange={(open) => !open && onClose()}>
      <DropdownMenuTrigger asChild>
        <span aria-hidden className="pointer-events-none fixed" style={{ left: at.x, top: at.y }} />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        key={`${at.x},${at.y}`}
        align="start"
        sideOffset={0}
        className="w-56"
        onContextMenu={(event) => event.preventDefault()}
        onCloseAutoFocus={(event) => event.preventDefault()}
      >
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
