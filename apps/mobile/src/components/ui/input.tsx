import type { ComponentProps } from 'react'
import { TextInput } from 'react-native'
import { cn } from '../../lib/utils'

/** The edge every field shares, also for a button that opens a picker. */
export const field = 'min-h-10 rounded-md border border-line2 bg-panel px-2.5'

export function Input({ className, ...props }: ComponentProps<typeof TextInput>) {
  return (
    <TextInput
      className={cn(field, 'py-2 text-base text-fg placeholder:text-dim focus:border-dim', className)}
      {...props}
    />
  )
}

export function Textarea({ className, ...props }: ComponentProps<typeof TextInput>) {
  return <Input multiline textAlignVertical="top" className={cn('min-h-20', className)} {...props} />
}
