import type { ReactNode } from 'react'

export function Kbd({ children }: { children: ReactNode }) {
  return <kbd className="rounded border border-line2 bg-panel px-1 font-sans text-xs text-muted">{children}</kbd>
}

/** The keys a list answers to, under it. */
export function KeyHints({ keys }: { keys: readonly (readonly [string, string])[] }) {
  return (
    <p className="mt-3 flex flex-wrap justify-end gap-x-3 gap-y-1 text-xs text-dim narrow:hidden">
      {keys.map(([key, label]) => (
        <span key={key} className="inline-flex items-center gap-1">
          {key.split(' ').map((one) => <Kbd key={one}>{one}</Kbd>)}
          {label}
        </span>
      ))}
    </p>
  )
}
