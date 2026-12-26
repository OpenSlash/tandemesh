import type { ComponentProps, ReactNode } from 'react'
import { ActivityIndicator, Pressable } from 'react-native'
import { cva, type VariantProps } from 'class-variance-authority'
import { useConnectivity } from '../../lib/SessionContext'
import { cn } from '../../lib/utils'
import { TextClassContext } from './text'

// The web's variants (web/src/components/ui/button.tsx); touch needs larger sizes.
const buttonVariants = cva('shrink-0 flex-row items-center justify-center gap-1.5 rounded-md border border-transparent', {
  variants: {
    variant: {
      primary: 'border-action-border bg-action active:opacity-80',
      secondary: 'border-line2 bg-panel2 active:opacity-80',
      outline: 'border-line2 active:opacity-80',
      ghost: 'active:bg-panel2',
      danger: 'bg-err/15 active:bg-err/25',
    },
    size: {
      sm: 'min-h-8 px-2.5',
      md: 'min-h-10 px-3.5',
      icon: 'h-9 w-9',
    },
  },
  defaultVariants: { variant: 'secondary', size: 'md' },
})

const buttonTextVariants = cva('font-medium', {
  variants: {
    variant: {
      primary: 'text-action-fg',
      secondary: 'text-fg',
      outline: 'text-muted',
      ghost: 'text-muted',
      danger: 'text-err',
    },
    size: { sm: 'text-sm', md: 'text-base', icon: '' },
  },
  defaultVariants: { variant: 'secondary', size: 'md' },
})

export type ButtonProps = Omit<ComponentProps<typeof Pressable>, 'children' | 'style'> &
  VariantProps<typeof buttonVariants> & {
    children?: ReactNode
    style?: ComponentProps<typeof ActivityIndicator>['style']
    /** Shows a spinner before the content, and takes no presses meanwhile. */
    loading?: boolean
    /** Asks the plane for something, so it rests while the plane does not answer. */
    online?: boolean
  }

export function Button({ className, variant, size, loading, online, disabled, children, ...props }: ButtonProps) {
  const { offline } = useConnectivity()
  const inactive = Boolean(disabled || loading || (online && offline))
  const text = buttonTextVariants({ variant, size })
  return (
    <TextClassContext.Provider value={text}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ disabled: inactive, busy: Boolean(loading) }}
        disabled={inactive}
        hitSlop={size === 'icon' ? 6 : undefined}
        className={cn(buttonVariants({ variant, size }), inactive && 'opacity-50', className)}
        {...props}
      >
        {loading ? <ActivityIndicator size="small" className={text} /> : null}
        {children}
      </Pressable>
    </TextClassContext.Provider>
  )
}
