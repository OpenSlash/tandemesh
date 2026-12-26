import type { ComponentProps } from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '../../lib/utils'

const badgeVariants = cva(
  'inline-flex w-fit shrink-0 items-center gap-1 whitespace-nowrap rounded border border-transparent px-1.5 py-px text-xs [&>svg]:pointer-events-none [&>svg]:shrink-0',
  {
    variants: {
      variant: {
        secondary: 'bg-panel2 text-muted',
        outline: 'border-line2 text-muted',
        accent: 'bg-accent2/10 text-accent2',
        info: 'border-info/30 bg-info/10 text-info',
        ok: 'border-ok/30 bg-ok/10 text-ok',
        warn: 'border-warn/30 bg-warn/10 text-warn',
        err: 'border-err/30 bg-err/10 text-err',
      },
    },
    defaultVariants: { variant: 'secondary' },
  },
)

export type BadgeVariant = NonNullable<VariantProps<typeof badgeVariants>['variant']>

/** A word or two about the thing beside it: its state, a label, where it is from. */
export function Badge({ className, variant, ...props }: ComponentProps<'span'> & VariantProps<typeof badgeVariants>) {
  return <span data-slot="badge" className={cn(badgeVariants({ variant }), className)} {...props} />
}
