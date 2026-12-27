import type { ReactTestInstance } from 'react-test-renderer'
import { Button } from '../src/components/ui/button'

/** The buttons whose text, or name when they show an icon, is `label`, also when a test replaces the Button component. */
export const buttons = (root: ReactTestInstance, label: string) =>
  root.findAll((node) => node.type === Button && (node.props.accessibilityLabel === label || node.props.children?.props?.children === label))
