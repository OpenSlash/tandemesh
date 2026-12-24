import type { ComponentProps } from 'react'
import { cn } from '../../lib/utils'

/** The framed box a table scrolls in; what stands in for an empty table goes in it too. */
export function TableFrame({ className, ...props }: ComponentProps<'div'>) {
  return <div data-slot="table-container" className={cn('overflow-x-auto rounded-lg border border-line', className)} {...props} />
}

/** Columns keep the width they are given, so a long text is cut instead of squeezing the others. */
export function Table({ className, ...props }: ComponentProps<'table'>) {
  return <table data-slot="table" className={cn('w-full table-fixed text-left', className)} {...props} />
}

export function TableHeader(props: ComponentProps<'thead'>) {
  return <thead data-slot="table-header" {...props} />
}

export function TableBody(props: ComponentProps<'tbody'>) {
  return <tbody data-slot="table-body" {...props} />
}

export function TableRow({ className, ...props }: ComponentProps<'tr'>) {
  return (
    <tr
      data-slot="table-row"
      className={cn(
        'text-base [tbody_&]:border-t [tbody_&]:border-line [tbody_&]:hover:bg-panel/40 [thead_&]:bg-panel/80 [thead_&]:text-xs [thead_&]:uppercase [thead_&]:tracking-wider [thead_&]:text-dim',
        className,
      )}
      {...props}
    />
  )
}

export function TableHead({ className, ...props }: ComponentProps<'th'>) {
  return <th data-slot="table-head" className={cn('truncate px-3 py-2 font-medium', className)} {...props} />
}

export function TableCell({ className, ...props }: ComponentProps<'td'>) {
  return <td data-slot="table-cell" className={cn('px-3 py-2', className)} {...props} />
}
