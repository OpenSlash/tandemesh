import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { Slot } from 'radix-ui'
import { cn } from '../../lib/utils'

const buttonVariants = cva(
  'inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-md text-base font-medium outline-none transition-all focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0',
  {
    variants: {
      variant: {
        primary: 'border border-action-border bg-action text-action-fg hover:bg-action-hover',
        secondary: 'border border-line2 bg-panel2 text-fg hover:bg-line/40',
        outline: 'border border-line text-muted hover:text-fg',
        ghost: 'text-muted hover:bg-panel2 hover:text-fg',
        danger: 'bg-err/15 text-err hover:bg-err/25 focus-visible:ring-err/30',
      },
      size: {
        xs: 'h-6 gap-1 px-1.5 text-xs font-normal',
        sm: 'h-7 px-2.5',
        md: 'h-8 px-3',
        icon: 'h-7 w-7',
        'icon-xs': 'h-6 w-6',
        // Beside a text: easy to hit, yet takes no more room than its icon.
        'icon-inline': '-m-1 h-[22px] w-[22px]',
      },
    },
    defaultVariants: { variant: 'secondary', size: 'md' },
  },
)

export type ButtonProps = React.ComponentProps<'button'> & VariantProps<typeof buttonVariants> & { asChild?: boolean }

export function Button({ className, variant, size, asChild = false, ...props }: ButtonProps) {
  const Comp = asChild ? Slot.Root : 'button'
  return <Comp data-slot="button" className={cn(buttonVariants({ variant, size }), className)} {...props} />
}
