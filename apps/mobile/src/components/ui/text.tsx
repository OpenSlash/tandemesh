import { createContext, useContext, type ComponentProps } from 'react'
import { Text as RNText } from 'react-native'
import { Slot } from '@rn-primitives/slot'
import { cn } from '../../lib/utils'

/** Classes a control gives the text and icons inside it, which React Native does not inherit. */
export const TextClassContext = createContext<string | undefined>(undefined)

export function Text({ className, asChild = false, ...props }: ComponentProps<typeof RNText> & { asChild?: boolean }) {
  const textClass = useContext(TextClassContext)
  const Component = asChild ? Slot : RNText
  return <Component className={cn('text-base text-fg', textClass, className)} {...props} />
}
