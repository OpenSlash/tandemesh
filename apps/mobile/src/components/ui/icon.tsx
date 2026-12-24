import { useContext } from 'react'
import type { LucideIcon, LucideProps } from 'lucide-react-native'
import { cssInterop } from 'nativewind'
import { cn } from '../../lib/utils'
import { TextClassContext } from './text'

type IconProps = LucideProps & { as: LucideIcon }

function IconImpl({ as: IconComponent, ...props }: IconProps) {
  return <IconComponent {...props} />
}

cssInterop(IconImpl, {
  className: {
    target: 'style',
    // Without the colour as a prop, HarmonyOS keeps drawing the one of the theme before.
    nativeStyleToProp: { height: 'size', width: 'size', color: true },
  },
})

/** A Lucide icon that takes class names, and its colour from the control around it. */
export function Icon({ className, size = 16, ...props }: IconProps) {
  const textClass = useContext(TextClassContext)
  return <IconImpl className={cn('text-fg', textClass, className)} size={size} {...props} />
}
