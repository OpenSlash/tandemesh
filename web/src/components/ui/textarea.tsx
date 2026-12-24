import * as React from 'react'
import { cn } from '../../lib/utils'
import { field } from './input'

export function Textarea({ className, ...props }: React.ComponentProps<'textarea'>) {
  return <textarea data-slot="textarea" className={cn(field, 'py-1.5 leading-5', className)} {...props} />
}
